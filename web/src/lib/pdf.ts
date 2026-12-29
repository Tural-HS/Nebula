// Opening our own server's PDFs (LibreOffice's) with pdf.js. Imported
// dynamically: pdf.js is only fetched by those who look at a document.
import type { PDFDocumentLoadingTask } from "pdfjs-dist";

export async function openPdf(data: Uint8Array): Promise<PDFDocumentLoadingTask> {
  const [pdfjs, worker] = await Promise.all([
    import("pdfjs-dist/legacy/build/pdf.mjs"),
    import("pdfjs-dist/legacy/build/pdf.worker.min.mjs?url"),
  ]);
  pdfjs.GlobalWorkerOptions.workerSrc = worker.default;
  // pdf.js 6 has no eval; no XFA forms, no WebAssembly decoders (CSP allows
  // neither).
  return pdfjs.getDocument({ data, enableXfa: false, useWasm: false });
}
