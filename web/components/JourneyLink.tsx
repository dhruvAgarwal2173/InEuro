"use client";

import Link from "next/link";
import type { ReactNode } from "react";
import { setPlace } from "@/lib/journey";

// A step link inside a journey: records which step was opened before navigating.
export default function JourneyLink({ href, id, step, className, children }: { href: string; id: string; step: number; className?: string; children: ReactNode }) {
  return (
    <Link href={href} className={className} data-cta={`step_${id}`} onClick={() => setPlace({ id, step })}>
      {children}
    </Link>
  );
}
