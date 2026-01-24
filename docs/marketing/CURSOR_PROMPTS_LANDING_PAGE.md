# Cursor prompt script: build the landing page (start → finish)

This is a **copy/paste** sequence of prompts you can feed to Cursor to build the landing page described in `docs/marketing/LANDING_PAGE_PROJECT_PLAN.md`.

Assumptions (edit if needed):

- We will create a new folder: `website/`
- Stack: **Astro + Tailwind** (static site, fast, simple)
- Deploy target: **Vercel** (or Netlify). GitHub Pages also works with static output.
- Primary CTA: **Book a paid pilot** (link to a calendar URL you’ll provide later)
- Secondary CTA: **Quickstart install** (links to `docs/QUICKSTART.md` in this repo)

If you prefer Next.js instead of Astro, keep the same prompts but ask Cursor to scaffold Next.js with static export.

---

## Prompt 0 — Guardrails (paste once at the start)

Copy/paste:

“You are building a marketing landing page for this repo based on `docs/marketing/LANDING_PAGE_PROJECT_PLAN.md`.

Constraints:
- The site must look modern and ‘human-made’ (serious infra tool). Avoid heavy gradients, stock 3D blobs, and generic AI-y marketing copy.
- Use concrete product specifics: `Incident` CRD (`incidents.rca.aimarjs.io`), deterministic-first, bounded evidence, `TARGET_NAMESPACES`, `DEDUPE_WINDOW_SECONDS`, evidence bounds env vars, `AI_ENABLED=false`, and `deploy/networkpolicies/`.
- Prefer accessibility and performance: minimal JS, good contrast, reduced motion.
- Create the site in a new folder `website/` using Astro + Tailwind, and keep the landing as a single page.

Work in small steps and verify by running the dev server when needed.”

---

## Prompt 1 — Scaffold the site (Astro + Tailwind)

Copy/paste:

“Create a new `website/` Astro project in this repo with Tailwind configured.

Requirements:
- Use TypeScript.
- Configure formatting (Prettier) if Astro template doesn’t include it.
- Add `website/README.md` with local dev instructions.
- Ensure `npm run dev`, `npm run build`, and `npm run preview` work from `website/`.

After scaffolding, show me the new file tree under `website/` and the commands to run locally.”

---

## Prompt 2 — Base layout + design tokens (look & feel)

Copy/paste:

“Implement the base layout and design system in `website/`:

- Near-white background, ink text, and a single accent color (deep blue or green).
- Typography: Inter (or system font stack if you prefer). Strong heading scale and readable body.
- Create a small set of reusable components:
  - `Button` (primary/secondary/link)
  - `Card`
  - `Badge`
  - `Section` wrapper (consistent vertical spacing)
  - `CodeSnippet` with copy-to-clipboard (tiny, minimal JS)
- Add a sticky header that shrinks slightly on scroll (respect reduced motion).

Keep styling consistent and minimal: thin borders, subtle shadows only where functional. No ‘AI gradient soup’.

Show me the key files you changed/created and how to preview them.”

---

## Prompt 3 — Build the single-page structure (sections + anchors)

Copy/paste:

“Create the landing page at `website/src/pages/index.astro` implementing the section order and anchors from `docs/marketing/LANDING_PAGE_PROJECT_PLAN.md`:

Header nav anchors: Product, How it works, Security, Pricing, OSS, FAQ.

Sections to implement:
- Hero (headline, subheadline, CTA buttons)
- Outcomes (3 cards)
- Product highlights (6 tiles)
- How it works (4-step diagram-like layout)
- Security & privacy (trust builder + proof links)
- Pricing (concise tiers + CTA)
- OSS (what’s OSS vs paid + links)
- FAQ (6–10 Q/A)
- Final CTA block (short form)
- Footer

Include placeholders for the hero screenshot and the architecture SVG in `website/public/`:
- `website/public/img/slack-thread-hero.png` (placeholder)
- `website/public/img/architecture.svg` (placeholder)

Use clean, specific copy (no buzzword filler).”

---

## Prompt 4 — Copy pass (tight, specific, non-AI)

Copy/paste:

“Rewrite the landing page copy to be tighter and more specific, while keeping the structure.

Rules:
- Every claim should be concrete and tied to the product knobs and docs.
- Avoid generic lines like ‘unlock insights’ or ‘revolutionize’.
- Keep paragraphs short; prefer bullets and labeled sections.

Add ‘proof links’ in the Security & privacy section pointing to:
- `docs/RUNBOOK.md` (privacy mode + key knobs)
- `deploy/networkpolicies/`
- `docs/CRD.md` or any relevant CRD doc
- `docs/ARCHITECTURE.MD`

Show me the final hero headline + subheadline and the updated Security & privacy block.”

---

## Prompt 5 — Pricing + Pilot CTA integration (reuse existing docs)

Copy/paste:

“Align the landing page Pricing section with:
- `docs/marketing/PRICING.md`
- `docs/marketing/PILOT_SOW.md`

Requirements:
- Keep the landing pricing concise (summary), but include the exact price ranges and what’s included at a high level.
- Add a link to ‘Full pricing details’ (pointing to a future `/pricing` page OR directly to the GitHub doc for now).
- Ensure the primary CTA ‘Book a paid pilot’ appears under pricing and at the top.

Also add a short ‘What we need from you’ bullet list near the CTA (namespaces, Slack vs PD, AI stance).”

---

## Prompt 6 — Forms and conversion UX (no heavy backend)

Copy/paste:

“Implement the ‘Book a paid pilot’ CTA in a way that works without a custom backend:

Option A (preferred): link to a calendar URL stored in a config file (placeholder for now).
Option B: a simple mailto fallback.

Add a short form in the final CTA block that either:
- Submits to a simple endpoint (Netlify Forms or Formspree) using environment variables for the endpoint, OR
- Falls back to mailto with prefilled subject/body.

Requirements:
- 5–7 fields max: name, email, company, #clusters, notification target (Slack/PagerDuty), AI stance.
- Clear privacy note.
- Good success/failure UX states.

Keep JS minimal and accessible.”

---

## Prompt 7 — Real-looking visuals (avoid AI vibes)

Copy/paste:

“Improve the visuals while keeping them credible:

- Build a ‘Slack thread’ hero mock component (HTML/CSS) that looks like a real Slack message (no trademarked Slack assets if that’s a concern), or keep the image but style the frame.
- Add a small ‘privacy mode enabled’ badge in the hero variant.
- Create an `ArchitectureDiagram` component that renders a simple SVG with labels: Controller → Worker → Incident CRD → Notifier.

Avoid generic icon packs; if you use icons, use a single consistent set and keep them subtle.”

---

## Prompt 8 — Performance, a11y, and polish checklist

Copy/paste:

“Do a polish pass focused on performance and accessibility:

- Ensure fonts are loaded efficiently (or use system stack).
- Make sure images are optimized and have alt text.
- Add `prefers-reduced-motion` handling for animations and header shrink.
- Verify color contrast and keyboard navigation.
- Add SEO basics: title, meta description, OpenGraph tags, canonical URL placeholder.
- Add a sitemap and robots.txt if appropriate for Astro static output.

Then run `npm run build` and fix any issues.”

---

## Prompt 9 — Add a `/pricing` page (optional but recommended)

Copy/paste:

“Create a `/pricing` page (`website/src/pages/pricing.astro`) that expands on the landing pricing section.

Source of truth:
- `docs/marketing/PRICING.md`
- `docs/marketing/PILOT_SOW.md`

Requirements:
- A clean tier comparison table (Starter vs Standard).
- A detailed pilot section (what’s included + timeline).
- A short FAQ specific to pricing/procurement.
- CTA repeated at top and bottom.”

---

## Prompt 10 — Deployment plan (Vercel/Netlify/GitHub Pages)

Copy/paste:

“Add deployment documentation and config for hosting the static site.

Requirements:
- Add `website/README.md` sections for Vercel and Netlify deploy.
- If GitHub Pages is feasible, add the simplest workflow and document it.
- Ensure base path handling is correct for the chosen host.

Show me the exact deploy steps and any required environment variables.”

---

## Prompt 11 — Final QA checklist (ship)

Copy/paste:

“Do a final QA against `docs/marketing/LANDING_PAGE_PROJECT_PLAN.md` acceptance criteria:

- Mobile + desktop layout
- Anchors/nav work
- CTAs work (pilot booking + quickstart)
- Security/privacy claims have proof links
- Pricing matches `docs/marketing/PRICING.md`
- Form UX states are solid
- `npm run build` and `npm run preview` work

List any remaining TODOs (assets like real screenshots) and where to drop them in `website/public/`.”

