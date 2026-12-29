// Plain-language explanations of the registrations and papers that scheme pages ask for.
// Written for an owner who has never dealt with an export office. Shown as a small
// expandable note next to the first mention on a page.
//
// href: a path on this site (a guide of ours) or an official address. Official addresses
// were opened and checked on 28 Dec 2026, except where noted.

export interface Term {
  id: string;
  match: RegExp; // how the term appears in catalogue text
  name: string; // completes "What is ...?"
  what: string;
  get: string; // how to get it or set it up
  links: { label: string; href: string }[];
}

export const glossary: Term[] = [
  {
    id: "iec",
    match: /\bIEC\b|Importer[- ]Exporter Code|export licence number/i,
    name: "an Importer-Exporter Code (IEC)",
    what: "A number that identifies your business for import and export. It uses the same ten characters as your business PAN, but having a PAN does not mean you have an IEC: DGFT has to issue it to you. Customs and your bank ask for it on every shipment, and almost every export scheme asks for it first.",
    get: "You apply online on the DGFT website with your PAN, a bank account and your business address. It is issued to the business, not to a person. Once a year you must confirm on the DGFT website that your details are still correct, or the IEC stops working.",
    links: [{ label: "Our step-by-step guide to applying for an IEC", href: "guides/iec-application" }],
  },
  {
    id: "dgft-login",
    match: /login on the DGFT|DGFT (website|portal|Customer Portal)|dgft\.gov\.in/i,
    name: "a DGFT login",
    what: "DGFT is the government office that runs export schemes. Its website is where you apply for an IEC and for most schemes. A login is a user name and password for one person, which is then linked to the business's IEC.",
    get: "You sign up with an email address and a mobile phone to receive one-time codes.",
    links: [{ label: "Our guide to creating a DGFT account", href: "guides/dgft-account" }],
  },
  {
    id: "icegate",
    match: /ICEGATE/i,
    name: "ICEGATE",
    what: "The Customs department's website. The export declaration for each shipment (the shipping bill) is filed here, and refunds such as RoDTEP and duty drawback are tracked and credited through it.",
    get: "You register once using your IEC. Many small exporters have a customs broker (clearing agent) file their shipping bills for them. Even so, the ICEGATE account and the refunds in it belong to your business, so keep the login with you and not only with the broker.",
    links: [{ label: "ICEGATE website (Customs)", href: "https://www.icegate.gov.in/" }],
  },
  {
    id: "dsc",
    match: /Digital Signature|\bDSC\b/i,
    name: "a Digital Signature Certificate (DSC)",
    what: "A USB token that works as a person's signature on government websites. It is issued in the name of one person in the firm, such as the owner or a partner, and that person signs applications on the firm's behalf.",
    get: "You buy it from an agency licensed by the government, after an identity check. Ask for a Class 3 certificate, which is the kind DGFT accepts. It is valid for a fixed period, usually one to three years, and has to be renewed before it runs out.",
    links: [{ label: "Government list of licensed agencies", href: "https://cca.gov.in/licensed_ca.html" }],
  },
  {
    id: "esign",
    match: /Aadhaar e-?sign/i,
    name: "Aadhaar e-sign",
    what: "A way to sign an online form with a one-time code sent to the mobile number linked to your Aadhaar. There is no token to buy.",
    get: "It works only if your current mobile number is linked to your Aadhaar. If it is not, an Aadhaar enrolment centre can update it.",
    links: [{ label: "UIDAI (Aadhaar) website", href: "https://uidai.gov.in/" }], // could not be opened from our network when checked
  },
  {
    id: "rcmc",
    match: /RCMC|Registration-cum-Membership|Membership of (the|an) export (promotion )?council|export council or commodity board/i,
    name: "an RCMC (council membership certificate)",
    what: "A certificate that your business is a member of the export promotion council or commodity board for your product, for example the apparel council for garments or the Coconut Development Board for coconut products. Many schemes pay only to members.",
    get: "You apply through the DGFT website and pay the council's membership fee. If no council covers your product, the Federation of Indian Export Organisations (FIEO) issues it.",
    links: [{ label: "Our guide to getting an RCMC through FIEO", href: "guides/fieo-membership" }],
  },
  {
    id: "udyam",
    match: /Udyam|MSME registration/i,
    name: "Udyam registration",
    what: "The government's registration for micro, small and medium businesses. It gives you a number starting with UDYAM, which proves your business size to banks and to schemes meant for small businesses.",
    get: "You register online with the owner's Aadhaar and the business PAN. The government charges no fee for it and no papers are uploaded.",
    links: [{ label: "Udyam registration website (Ministry of MSME)", href: "https://udyamregistration.gov.in/" }],
  },
  {
    id: "ad-code",
    match: /Authorised Dealer code|\bAD code\b/i,
    name: "an Authorised Dealer (AD) code",
    what: "A code that identifies the bank branch that receives your export payments. Customs uses it to match each shipment with the money that comes in for it.",
    get: "Ask your bank branch for an AD code letter. It is then registered on ICEGATE for each port you ship from; your customs broker can help with this.",
    links: [{ label: "ICEGATE website (Customs)", href: "https://www.icegate.gov.in/" }],
  },
  {
    id: "escrip",
    match: /\be-?Scrip\b/i,
    name: "an e-Scrip account",
    what: "A credit ledger inside your ICEGATE login. Refunds under RoDTEP and RoSCTL do not arrive as money in your bank. They arrive here as credit, which you can use to pay customs duty on goods you import, or transfer to another business that can use it.",
    get: "You create it once from inside your ICEGATE login, separately for each scheme.",
    links: [{ label: "ICEGATE website (Customs)", href: "https://www.icegate.gov.in/" }],
  },
  {
    id: "gst",
    match: /\bGST\b/,
    name: "GST registration",
    what: "Your registration for Goods and Services Tax, shown by a 15-character number called a GSTIN. Export paperwork and refunds are matched against it.",
    get: "You apply online on the GST website with your PAN, business address proof and bank details.",
    links: [
      { label: "GST website", href: "https://www.gst.gov.in/" },
      { label: "Official guide to GST registration", href: "https://tutorial.gst.gov.in/userguide/registration/index.htm" },
    ],
  },
  {
    id: "trade-connect",
    match: /Trade Connect|trade\.gov\.in/i,
    name: "Trade Connect",
    what: "A government website for exporters. Applications for trade-fair support and some newer schemes are made here.",
    get: "You sign in with your DGFT email and password, then link your IEC.",
    links: [{ label: "Our guide to signing in to Trade Connect", href: "guides/trade-connect-account" }],
  },
  {
    id: "denied",
    match: /Denied Entity List/i,
    name: "the Denied Entity List",
    what: "DGFT's list of businesses barred from export benefits, usually because an earlier export commitment was not completed. A business that is new to exporting is not normally on it.",
    get: "There is nothing to set up. Your status shows in your IEC details on the DGFT website.",
    links: [{ label: "Our guide to creating a DGFT account", href: "guides/dgft-account" }],
  },
  {
    id: "shipping-bill",
    match: /shipping bill/i,
    name: "a shipping bill",
    what: "The export declaration filed with Customs for each shipment. It lists what you are sending, its value and its tariff code. Refund claims are made by ticking a declaration on it.",
    get: "It is filed on ICEGATE for every shipment, usually by your customs broker using the invoice and packing list you give them.",
    links: [{ label: "ICEGATE website (Customs)", href: "https://www.icegate.gov.in/" }],
  },
  {
    id: "pan",
    match: /\bPAN\b/,
    name: "a PAN",
    what: "The Permanent Account Number from the Income Tax Department. A business needs its own PAN; a sole proprietor uses their personal one.",
    get: "You apply online through the Income Tax Department's website.",
    links: [{ label: "Income Tax Department website", href: "https://www.incometax.gov.in/iec/foportal/" }],
  },
  {
    id: "fob",
    match: /\bFOB\b|free on board/i,
    name: "FOB value",
    what: "The price of your goods once they are loaded for export at the Indian port or airport. It does not include the freight and insurance to carry them abroad. Most refunds are worked out as a share of this value.",
    get: "It is the value shown on your export invoice and shipping bill. Your customs broker enters it.",
    links: [],
  },
  {
    id: "cif",
    match: /\bCIF\b/,
    name: "CIF value",
    what: "The price of imported goods including the cost of the goods, the insurance and the freight to bring them to India. Customs duty on imports is worked out on this value.",
    get: "It is shown on the import papers (the bill of entry).",
    links: [],
  },
  {
    id: "leo",
    match: /let export order|\bLEO\b/i,
    name: "a Let Export Order",
    what: "The Customs officer's permission for your shipment to leave India, given after the shipping bill and the goods are checked. Its date often decides which rate or rule applies.",
    get: "Customs issues it for each shipment. Your customs broker can tell you the date.",
    links: [],
  },
  {
    id: "ebrc",
    match: /e-?BRC|bank realisation/i,
    name: "an e-BRC (bank realisation certificate)",
    what: "Your bank's electronic record that the payment for an export has been received. Schemes use it as proof that you were paid.",
    get: "Your bank creates it after the payment arrives. You can see it in your DGFT login.",
    links: [{ label: "Our guide to creating a DGFT account", href: "guides/dgft-account" }],
  },
  {
    id: "bill-of-entry",
    match: /bill of entry/i,
    name: "a bill of entry",
    what: "The import declaration filed with Customs for goods coming into India. It is the import counterpart of the shipping bill.",
    get: "It is filed on ICEGATE for each import, usually by your customs broker.",
    links: [{ label: "ICEGATE website (Customs)", href: "https://www.icegate.gov.in/" }],
  },
  {
    id: "export-obligation",
    match: /export obligation/i,
    name: "an export obligation",
    what: "The amount you promise to export in return for a duty benefit, such as importing machinery or materials without duty. If you export less, the duty saved has to be paid back with interest.",
    get: "It is fixed when the authorisation is issued and is written on it.",
    links: [],
  },
  {
    id: "scroll",
    match: /\bscroll\b/i,
    name: "a scroll",
    what: "The list Customs prepares of the refund claims it has allowed, shipping bill by shipping bill. Once a claim is on a scroll, the money or credit for it is released.",
    get: "Customs generates it. You do nothing; it shows in your ICEGATE login.",
    links: [{ label: "ICEGATE website (Customs)", href: "https://www.icegate.gov.in/" }],
  },
];

// The terms mentioned in a piece of text that have not been explained yet on this page.
export function termsIn(text: string, seen: Set<string>): Term[] {
  const found = glossary.filter((g) => !seen.has(g.id) && g.match.test(text));
  found.forEach((g) => seen.add(g.id));
  return found;
}
