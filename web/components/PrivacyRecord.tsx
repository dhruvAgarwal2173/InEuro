"use client";

import { useEffect, useState } from "react";
import { apiBase } from "@/lib/api";

// "See what we hold": the API's own answer for this browser (GET /v1/privacy/me), opened as it is.
// The address of the API depends on where the page was opened, so it is filled in by the browser.
export default function PrivacyRecord({ label }: { label: string }) {
  const [href, setHref] = useState(process.env.NEXT_PUBLIC_API_URL ? `${process.env.NEXT_PUBLIC_API_URL}/v1/privacy/me` : undefined);
  useEffect(() => setHref(`${apiBase()}/v1/privacy/me`), []);
  return (
    <a href={href} target="_blank" rel="noopener" data-cta="privacy_record" className="font-semibold text-accent underline underline-offset-4">
      {label}
    </a>
  );
}
