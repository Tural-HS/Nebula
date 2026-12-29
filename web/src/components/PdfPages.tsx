import { useEffect, useRef, useState } from "react";

import { tdoc } from "../i18n-documents";
import { cn } from "../lib/cn";
import { openPdf } from "../lib/pdf";
import { Button } from "./ui";

/** Issued documents have one to three pages; the rest is in the download. */
const MAX_PAGES = 20;
/** Sharp when enlarged, without a canvas iOS would refuse. */
const MAX_WIDTH = 1800;

/**
 * A PDF drawn page by page, for phones (ADR-0095): in a frame iOS shows only
 * the first page and Android shows nothing. "Enlarge" doubles the page,
 * which then scrolls sideways.
 */
export default function PdfPages({ blob, title }: { blob: Blob; title: string }) {
  const box = useRef<HTMLDivElement>(null);
  const [zoom, setZoom] = useState(false);
  const [state, setState] = useState<"loading" | "ready" | "failed">("loading");

  useEffect(() => {
    const el = box.current;
    if (!el) return;
    let stop = false;
    const stopped = () => stop;
    let destroy: (() => void) | undefined;
    const draw = async () => {
      const task = await openPdf(new Uint8Array(await blob.arrayBuffer()));
      destroy = () => { void task.destroy(); };
      const doc = await task.promise;
      const total = Math.min(doc.numPages, MAX_PAGES);
      for (let n = 1; n <= total && !stopped(); n++) {
        const page = await doc.getPage(n);
        const width = page.getViewport({ scale: 1 }).width;
        const viewport = page.getViewport({ scale: Math.min(MAX_WIDTH, el.clientWidth * 2 * window.devicePixelRatio) / width });
        const canvas = document.createElement("canvas");
        canvas.width = Math.ceil(viewport.width);
        canvas.height = Math.ceil(viewport.height);
        canvas.className = "block h-auto w-full rounded-md bg-white ring-1 ring-zinc-200 dark:ring-zinc-700";
        canvas.setAttribute("role", "img");
        canvas.setAttribute("aria-label", tdoc.previewPage(n, doc.numPages));
        await page.render({ canvas, viewport, background: "#ffffff" }).promise;
        if (stopped()) return;
        el.append(canvas);
        setState("ready");
      }
    };
    draw().catch((err: unknown) => {
      if (stopped()) return;
      console.error("pdf", err);
      setState("failed");
    }).finally(() => { destroy?.(); });
    return () => {
      stop = true;
      destroy?.();
      el.replaceChildren();
    };
  }, [blob]);

  return (
    <div className="space-y-2">
      {state === "loading" && <p role="status" className="text-sm text-zinc-500 dark:text-zinc-400">{tdoc.previewLoading}</p>}
      {state === "failed" && <p role="alert" className="text-sm text-red-700 dark:text-red-300">{tdoc.previewFailed}</p>}
      {state === "ready" && (
        <Button aria-pressed={zoom} className="w-full" onClick={() => { setZoom((z) => !z); }}>{zoom ? tdoc.previewShrink : tdoc.previewEnlarge}</Button>
      )}
      <div role="group" aria-label={title} className={cn("overflow-x-auto overscroll-x-contain", state !== "ready" && "h-0")}>
        <div ref={box} className={cn("space-y-2", zoom ? "w-[200%]" : "w-full")} />
      </div>
    </div>
  );
}
