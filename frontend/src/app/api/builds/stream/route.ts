import { connection } from "next/server";

import { isLocalRequest } from "@/features/builds/server/github";
import { hub } from "@/features/builds/server/hub";

/**
 * Live build news for the local Builds page, as Server-Sent Events: "builds" when GitHub has
 * something new, "mac" with the Mac's numbers, "log" when the running job printed new lines. The tab closes it while hidden. Only `next dev`.
 */
export async function GET(request: Request) {
  await connection();
  if (process.env.NODE_ENV !== "development" || !isLocalRequest(request)) return new Response("This address does not exist.", { status: 404 });

  const encoder = new TextEncoder();
  let leave = () => {};
  const stream = new ReadableStream<Uint8Array>({
    start(controller) {
      leave = hub.join((event, data) => {
        try {
          controller.enqueue(encoder.encode(`event: ${event}\ndata: ${JSON.stringify(data)}\n\n`));
        } catch {
          leave(); // the tab went away between two messages
        }
      });
      request.signal.addEventListener("abort", () => {
        leave();
        try {
          controller.close();
        } catch {
          // already closed
        }
      });
    },
    cancel() {
      leave();
    },
  });
  return new Response(stream, {
    headers: { "content-type": "text/event-stream", "cache-control": "no-store", connection: "keep-alive" },
  });
}
