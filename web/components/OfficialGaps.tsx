import type { Dictionary } from "@/dictionaries/en";
import type { Contact } from "@/lib/catalog";

// Details the official sources do not state, with the official helpdesk that can confirm them.
// Shown instead of leaving the reader to discover the gap on the government website.
export default function OfficialGaps({ items, contact, t }: { items: string[]; contact: Contact | null; t: Dictionary["schemes"] }) {
  if (items.length === 0 && !contact) return null;
  return (
    <section className="mt-10 rounded-2xl border border-line bg-soft p-5">
      {items.length > 0 && (
        <>
          <h2 className="text-xl font-bold">{t.notPublished}</h2>
          <p className="mt-1 text-muted">{t.notPublishedText}</p>
          <ul className="mt-3 list-disc space-y-1.5 pl-5">
            {items.map((it) => (
              <li key={it}>{it}</li>
            ))}
          </ul>
        </>
      )}
      {contact && (
        <div className={items.length > 0 ? "mt-5 border-t border-line pt-4" : ""}>
          <h2 className="text-lg font-bold">{t.contact}</h2>
          {contact.name && <p className="mt-1">{contact.name}</p>}
          <p className="mt-2 flex flex-wrap gap-3">
            {contact.phone && (
              <a href={`tel:${contact.phone.replace(/[^\d+]/g, "")}`} data-cta="contact_call" className="inline-flex min-h-12 items-center rounded-xl border border-accent bg-surface px-4 font-semibold text-accent">
                {t.call} {contact.phone}
              </a>
            )}
            {contact.email && (
              <a href={`mailto:${contact.email}`} data-cta="contact_email" className="inline-flex min-h-12 items-center break-all rounded-xl border border-accent bg-surface px-4 font-semibold text-accent">
                {t.email} {contact.email}
              </a>
            )}
          </p>
        </div>
      )}
    </section>
  );
}
