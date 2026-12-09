import { useMutation } from "@tanstack/react-query";
import { z } from "zod";

import { apiSend } from "@/lib/api/client";

/** Voice typing (owner, 9 Dec 2026): a short recording becomes words on the server, with Groq's speech model. */
export function useTranscribe() {
  return useMutation({
    mutationFn: (audio: Blob) => {
      const form = new FormData();
      form.append("audio", audio, "recording");
      return apiSend("POST", "/v1/ai/transcribe", form, z.object({ text: z.string() }), { timeoutMs: 35_000 });
    },
  });
}
