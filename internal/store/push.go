package store

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Tural-HS/Nebula/internal/webpush"
)

// Web Push subscriptions (ADR-0151). A push is only a hint that something is
// in the bell: it says what kind of notification and on which item key,
// never a title, a name or a text.

const (
	// JobSendPush sends a device what is new for it.
	JobSendPush = "push.send"

	// maxPushDevices is per user; subscribing one more drops the device not
	// opened for the longest time.
	maxPushDevices = 10
	// pushDeviceRetention: a device whose app was not opened this long is
	// forgotten (lost phones, removed apps).
	pushDeviceRetention = 90 * 24 * time.Hour
	// MaxSeparatePushes is the limit: more news than this arrives as one message with a
	// count. A morning's reminders must not ring a phone thirty times.
	MaxSeparatePushes = 3
	// pushMaxAge: older notifications are left to the bell. Longer than the
	// quiet hours, so what they held back is still announced.
	pushMaxAge = 24 * time.Hour
)

// pushRunAt is when a notification of workspace w is pushed: at the end of
// the current ten seconds, so a burst becomes one job, or at 08:00 when it
// is night (22:00 to 08:00) in the workspace's time zone.
const pushRunAt = `CASE
	WHEN (now() AT TIME ZONE w.timezone)::time >= '22:00' THEN ((now() AT TIME ZONE w.timezone)::date + 1 + time '08:00') AT TIME ZONE w.timezone
	WHEN (now() AT TIME ZONE w.timezone)::time < '08:00' THEN ((now() AT TIME ZONE w.timezone)::date + time '08:00') AT TIME ZONE w.timezone
	ELSE to_timestamp(floor(extract(epoch FROM now()) / 10) * 10 + 10) END`

var pushKeyContext = []byte("push_keys.private")

// PushSubscriptionInput is what a browser's PushSubscription.toJSON() holds
// (keys in base64url), plus the UI language of the device.
type PushSubscriptionInput struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
	Locale string `json:"locale"`
}

// PushKey returns the instance's VAPID key pair, creating it on first use.
func (s *Store) PushKey(ctx context.Context) (public, private []byte, err error) {
	if s.box == nil {
		return nil, nil, errors.New("NEBULA_ENCRYPTION_KEY is not configured")
	}
	read := func() (pub, sealed []byte, err error) {
		err = s.pool.QueryRow(ctx, `SELECT public_key, private_encrypted FROM push_keys`).Scan(&pub, &sealed)
		return
	}
	public, sealed, err := read()
	if errors.Is(err, pgx.ErrNoRows) {
		pub, priv, err := webpush.NewKey()
		if err != nil {
			return nil, nil, err
		}
		box, err := s.box.Seal(priv, pushKeyContext)
		if err != nil {
			return nil, nil, err
		}
		// Another replica may win the race; its key is the one read below.
		if _, err := s.pool.Exec(ctx, `INSERT INTO push_keys (public_key, private_encrypted) VALUES ($1, $2)
			ON CONFLICT (id) DO NOTHING`, pub, box); err != nil {
			return nil, nil, err
		}
		public, sealed, err = read()
		if err != nil {
			return nil, nil, err
		}
	} else if err != nil {
		return nil, nil, err
	}
	private, err = s.box.Open(sealed, pushKeyContext)
	return public, private, err
}

// reencryptPushKey re-seals the VAPID key when a retired key sealed it.
func (s *Store) reencryptPushKey(ctx context.Context, tx pgx.Tx) (int, error) {
	var sealed []byte
	err := tx.QueryRow(ctx, `SELECT private_encrypted FROM push_keys FOR UPDATE`).Scan(&sealed)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	pt, old, err := s.box.OpenWithInfo(sealed, pushKeyContext)
	if err != nil {
		return 0, errors.New("the push key cannot be decrypted with the configured keys")
	}
	if !old {
		return 0, nil
	}
	fresh, err := s.box.Seal(pt, pushKeyContext)
	if err != nil {
		return 0, err
	}
	_, err = tx.Exec(ctx, `UPDATE push_keys SET private_encrypted = $1`, fresh)
	return 1, err
}

// SavePushSubscription registers (or refreshes) a device of the user. An
// endpoint belongs to one browser: when someone else signs in there, it
// moves to them, and the earlier user's notifications stop arriving on it.
// A new owner starts from now: older notifications are not pushed.
// anyHost lifts the push service list (development and tests only).
func (s *Store) SavePushSubscription(ctx context.Context, userID uuid.UUID, in PushSubscriptionInput, anyHost bool) error {
	if in.Endpoint == "" || len(in.Endpoint) > 1024 || (!anyHost && !webpush.KnownHost(in.Endpoint)) {
		return invalid("endpoint", "must be an endpoint of a supported push service")
	}
	p256dh, err1 := base64.RawURLEncoding.DecodeString(in.Keys.P256dh)
	auth, err2 := base64.RawURLEncoding.DecodeString(in.Keys.Auth)
	if err1 != nil || err2 != nil || !webpush.ValidKeys(p256dh, auth) {
		return invalid("keys", "must be the browser's subscription keys")
	}
	if !slices.Contains([]string{"az", "en", "tr", "ru"}, in.Locale) {
		return invalid("locale", "must be az, en, tr or ru")
	}
	return s.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO push_subscriptions AS p (user_id, endpoint, p256dh, auth, locale, last_notification_id)
			VALUES ($1, $2, $3, $4, $5, COALESCE((SELECT max(id) FROM notifications WHERE recipient_id = $1), 0))
			ON CONFLICT (endpoint) DO UPDATE SET user_id = EXCLUDED.user_id, p256dh = EXCLUDED.p256dh, auth = EXCLUDED.auth,
				locale = EXCLUDED.locale, seen_at = now(),
				last_notification_id = CASE WHEN p.user_id = EXCLUDED.user_id THEN p.last_notification_id ELSE EXCLUDED.last_notification_id END`,
			userID, in.Endpoint, p256dh, auth, in.Locale); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM push_subscriptions WHERE id IN (
			SELECT id FROM push_subscriptions WHERE user_id = $1 ORDER BY seen_at DESC, created_at DESC OFFSET $2)`, userID, maxPushDevices)
		return err
	})
}

// DeletePushSubscription removes the user's device; an unknown endpoint (or
// someone else's) is a no-op, so signing out never fails on it.
func (s *Store) DeletePushSubscription(ctx context.Context, userID uuid.UUID, endpoint string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM push_subscriptions WHERE user_id = $1 AND endpoint = $2`, userID, endpoint)
	return err
}

// DropPushSubscription removes a subscription its push service no longer knows.
func (s *Store) DropPushSubscription(ctx context.Context, id uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM push_subscriptions WHERE id = $1`, id)
	return err
}

// EnqueuePushes schedules one job for every device of the people an event
// notified. Everything of the same ten seconds (or night) shares one job.
func (s *Store) EnqueuePushes(ctx context.Context, eventID int64) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO jobs (kind, payload, max_attempts, dedupe_key, run_at)
		SELECT $2, jsonb_build_object('subscription_id', t.id), 4, 'push:' || t.id::text || ':' || extract(epoch FROM t.at)::bigint::text, t.at
		FROM (SELECT p.id, `+pushRunAt+` AS at
			FROM notifications n
			JOIN workspaces w ON w.id = n.workspace_id
			JOIN push_subscriptions p ON p.user_id = n.recipient_id
			WHERE n.event_id = $1) t
		ON CONFLICT (dedupe_key) DO NOTHING`, eventID, JobSendPush)
	return err
}

// PushMessage is the payload the service worker shows. It passes through
// the browser vendor's push service encrypted, but ends up on a lock screen:
// no titles, names or texts. With Count set it stands for that many
// notifications at once.
type PushMessage struct {
	ID     int64  `json:"id,omitempty"`
	Kind   string `json:"kind,omitempty"`
	Key    string `json:"key,omitempty"` // item key, e.g. "QA-12"
	Count  int    `json:"count,omitempty"`
	URL    string `json:"url"`
	Unread int    `json:"unread"` // for the app icon's badge
	Locale string `json:"locale"`
}

// PushBatch is what one device should be sent now.
type PushBatch struct {
	Target   webpush.Subscription
	Messages []PushMessage
	LastID   int64 // the newest notification covered
}

// PendingPush collects a device's unread notifications that were not pushed
// yet and that its user may still see. ErrNotFound: the device is gone or
// its user was deactivated.
func (s *Store) PendingPush(ctx context.Context, subID uuid.UUID) (PushBatch, error) {
	var b PushBatch
	var userID uuid.UUID
	var last int64
	var locale string
	err := s.pool.QueryRow(ctx, `SELECT p.user_id, p.endpoint, p.p256dh, p.auth, p.locale, p.last_notification_id
		FROM push_subscriptions p JOIN users u ON u.id = p.user_id AND u.is_active WHERE p.id = $1`, subID).
		Scan(&userID, &b.Target.Endpoint, &b.Target.P256dh, &b.Target.Auth, &locale, &last)
	if errors.Is(err, pgx.ErrNoRows) {
		return b, ErrNotFound
	}
	if err != nil {
		return b, err
	}
	rows, err := s.pool.Query(ctx, `SELECT n.id, n.kind, w.slug, COALESCE(p.key, ''), COALESCE(i.number, 0), n.request_id`+notificationFrom+`
		  AND n.read_at IS NULL AND n.id > $2 AND n.created_at > now() - $3::interval
		ORDER BY n.id LIMIT $4`, userID, last, pushMaxAge.String(), UnreadCountCap)
	if err != nil {
		return b, err
	}
	b.Messages, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (PushMessage, error) {
		m := PushMessage{Locale: locale}
		var slug, project string
		var number int64
		var request *uuid.UUID
		if err := r.Scan(&m.ID, &m.Kind, &slug, &project, &number, &request); err != nil {
			return m, err
		}
		// The same targets as notificationHref in the web UI; slugs and
		// project keys are plain URL-safe characters.
		switch {
		case request != nil:
			m.URL = "/requests/m/" + request.String()
		case m.Kind == NotifyItemDeleted:
			m.Key = fmt.Sprintf("%s-%d", project, number)
			m.URL = "/w/" + slug + "/settings/changes?item=" + m.Key
		default:
			m.Key = fmt.Sprintf("%s-%d", project, number)
			m.URL = "/w/" + slug + "/p/" + project + "?item=" + strconv.FormatInt(number, 10)
		}
		return m, nil
	})
	if err != nil || len(b.Messages) == 0 {
		return b, err
	}
	b.LastID = b.Messages[len(b.Messages)-1].ID
	unread, err := s.UnreadNotifications(ctx, userID)
	if err != nil {
		return b, err
	}
	if len(b.Messages) > MaxSeparatePushes {
		b.Messages = []PushMessage{{Count: len(b.Messages), URL: "/", Locale: locale}}
	}
	for i := range b.Messages {
		b.Messages[i].Unread = unread
	}
	return b, nil
}

// MarkPushed moves the device's mark, so a retry does not repeat a message.
func (s *Store) MarkPushed(ctx context.Context, subID uuid.UUID, lastID int64) error {
	_, err := s.pool.Exec(ctx, `UPDATE push_subscriptions SET last_notification_id = GREATEST(last_notification_id, $2) WHERE id = $1`, subID, lastID)
	return err
}

// purgePushDevices forgets devices whose app was not opened for a long time.
func (s *Store) purgePushDevices(ctx context.Context) (int64, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM push_subscriptions WHERE seen_at < now() - $1::interval`, pushDeviceRetention.String())
	return tag.RowsAffected(), err
}
