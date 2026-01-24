# Landing page project plan (marketing site)

Goal: ship a modern, credible landing page for the Kubernetes RCA operator that converts **startup/scaleup** platform teams into **paid pilots** and **support subscribers**, while remaining OSS-friendly.

Non-goal: a full documentation portal (docs already live in `docs/`).

---

## 1) Target users, intent, and primary CTA

### Primary persona

- **Buyer**: Head of Platform / SRE lead at startup/scaleup
- **User**: on-call engineers in Slack
- **Core pain**: alert noise + slow triage + inconsistent RCAs + uncertainty about AI/privacy

### Primary CTA (above the fold and repeated)

- **Book a paid pilot** (calendar / email form)

### Secondary CTAs (for OSS trust + self-serve)

- **Quickstart install** (docs)
- **View on GitHub** (repo)
- **Read the Runbook** (ops trust)

---

## 2) Information architecture (single-page structure)

Order reflects the buyer’s mental model: “What is it?” → “Can I trust it?” → “Will it fit my cluster?” → “What does it cost?” → “How do we start?”

### Header (sticky)

- Logo + product name
- Nav: Product · How it works · Security · Pricing · OSS · FAQ
- CTA button: **Book a paid pilot**

### Hero (first screen)

**Headline options (pick one)**

- “Turn Kubernetes incidents into clear RCAs in Slack.”
- “Evidence-backed Kubernetes RCA, in minutes.”

**Subheadline**

“Deterministic-first incident analysis from events, pod status, and bounded logs. Optional AI with privacy mode and egress controls.”

**Primary CTA**: Book a paid pilot  
**Secondary CTA**: Quickstart install

**Hero visual (must look real)**

- A real screenshot/mock of a **Slack incident thread** with:
  - Deduped incident title
  - “Likely cause” + confidence
  - Evidence bullets (events + pod status + log excerpt counts)
  - “Next checks” section
  - A small “privacy mode enabled” badge (when `AI_ENABLED=false`)

### Social proof strip (lightweight, optional early)

- “Open source. Kubernetes-native. Runs in your cluster.” + logos only if real
- If no logos yet: use metrics proof (“bounded evidence”, “one incident → one thread”, “namespace-scoped”) instead of fake testimonials.

### Problem → outcome section

**Copy**

- “Alerts tell you *something happened*. They don’t tell you *why*.”
- “On-call shouldn’t spelunk events and logs during an incident.”

**3 outcome cards**

- Reduce time-to-understanding
- Deduped Slack-first triage
- Bounded evidence + policy-driven privacy

### Product highlights (what it does)

Use 6 concise feature tiles:

- Incident CRD (`incidents.rca.aimarjs.io`) as source of truth
- Deterministic classifiers for common failure modes
- Evidence packet: events + pod status + bounded logs
- Slack notifications (threads) + optional PagerDuty/Alertmanager
- Namespace scoping (`TARGET_NAMESPACES`)
- Privacy mode (`AI_ENABLED=false`) + NetworkPolicy options

### “How it works” (4 steps, diagram-style)

1. Controller detects failures → creates/updates `Incident`
2. Worker collects bounded evidence
3. Deterministic classification (optional AI enrichment if enabled)
4. Updates `Incident.status` + sends notifications

Add a link to `docs/ARCHITECTURE.MD` for engineers.

### Security & privacy (trust builder)

This is a conversion-critical section for modern teams.

Key points:

- Deterministic-first: works with AI disabled
- AI is opt-in (`AI_ENABLED`)
- Evidence is bounded (window + max lines/bytes)
- Egress can be restricted via NetworkPolicy:
  - privacy mode
  - notifications-only
  - provider-only

Link targets:
- `docs/RUNBOOK.md` (privacy mode section)
- `deploy/networkpolicies/` (policies)

### Pricing (summary)

Mirror `docs/marketing/PRICING.md`, but keep the landing concise.

- Paid pilot / onboarding (one-time): €2k–€7k
- Starter support (monthly): €300–€900
- Standard support (monthly): €1.5k–€4k
- Add-ons: extra clusters, PagerDuty setup, security review, custom routing/playbooks

CTA under pricing: **Book a paid pilot**

### OSS section (credibility + self-serve)

- What’s OSS: core operator + deterministic analysis
- What’s paid: onboarding/time-to-value + support + optional services
- Links: Quickstart, Runbook, GitHub

### FAQ (objection handling)

Include 6–10 crisp Q/As:

- “Do we have to enable AI?” (No; `AI_ENABLED=false` is supported.)
- “Will this spam Slack?” (Scope + dedupe + severity threshold; tuning included.)
- “What data do you collect?” (events, pod status, bounded logs; configurable limits.)
- “Can we restrict egress?” (Yes; NetworkPolicies provided.)
- “Does it replace observability tooling?” (No; it explains Kubernetes signals.)
- “What’s required to run it?” (K8s version, RBAC, optional Slack secret.)

### Final CTA block (end of page)

- Short restatement of value
- CTA: Book a paid pilot
- Tiny form: name, email, company, #clusters, Slack/PagerDuty, AI policy preference

### Footer

- Links: Docs, GitHub, Security, Pricing, Contact
- License note

---

## 3) Landing page copy (ready-to-use draft)

### Hero

**Headline**  
Turn Kubernetes incidents into clear RCAs in Slack.

**Subheadline**  
Deterministic-first analysis from events, pod status, and bounded logs. Optional AI with privacy mode and egress controls.

**CTA buttons**  
- Book a paid pilot  
- Quickstart install

### Value bullets (under hero)

- **Evidence-backed**: see the “why” with links to the exact signals.  
- **Low-noise**: one incident → one evolving thread (dedupe window).  
- **Policy-controlled**: namespace-scoped, bounded evidence, AI opt-in.

### Security block (copy)

“You can run Kubernetes RCA in deterministic-only mode. When AI is enabled, evidence is bounded and egress can be restricted with NetworkPolicies. Privacy mode (`AI_ENABLED=false`) ensures no external AI calls are made.”

### Pricing microcopy (copy)

“Start with a paid pilot to get it working in your cluster and tuned. Continue month-to-month support if you want upgrades, tuning, and incident-assist.”

---

## 4) Look & feel (modern, human-made)

Design intent: “serious infra tool”, not playful SaaS, not AI-generated gradient soup.

### Visual language

- **Palette**: near-white background + ink text + one accent color (e.g. deep blue or green). Limit to 1–2 accents total.
- **Typography**: modern sans (e.g. Inter / SF) with deliberate scale; strong headings, comfortable body.
- **Layout**: 12-column grid, generous whitespace, sharp hierarchy.
- **Style**: subtle borders, soft shadows only where functional (cards), minimal gradients (if any).
- **Imagery**: real product outputs (Slack thread, YAML snippet, incident status excerpt). Avoid abstract AI art.

### UI components (consistent system)

- Buttons: primary (solid), secondary (outline), tertiary (link)
- Cards: 8–12px radius, thin border, hover elevation
- Badges: “Deterministic-first”, “Privacy mode”, “Kubernetes-native”
- Code blocks: monospace, copy button, short snippets only
- Tabs: “Deterministic” vs “AI-enabled” to show policy differences

### Micro-interactions (tasteful)

- Sticky header that shrinks on scroll
- Section reveal animations: subtle fade/translate (short duration, disabled for reduced motion)
- Copy-to-clipboard for env var examples

### What to avoid (the “AI-built” smell)

- Overuse of vague buzzwords (“revolutionize”, “agentic”, “autonomous”)
- Long generic paragraphs without specifics
- Random icon styles and inconsistent spacing
- Heavy gradients, glassmorphism everywhere, stock 3D blobs
- Fake testimonials/logos

---

## 5) UX behavior (conversion + trust)

### Navigation UX

- Keep the page **one scroll** for the key decision path:
  - Hero → How it works → Security → Pricing → CTA

### Forms UX

- “Book pilot” form should be:
  - short (5–7 fields max)
  - clear privacy note (“We only use this to contact you.”)
  - success state with next steps (“We’ll reply within 1 business day.”)

### Engineer trust UX

Every marketing claim should have a “proof link”:

- “Privacy mode” → link to runbook section
- “NetworkPolicy options” → link to `deploy/networkpolicies/`
- “Evidence bounds” → link to runbook knobs
- “Incident CRD” → link to CRD docs

---

## 6) Page content requirements (assets)

### Required assets (ship v1 with these)

- 1 high-quality hero screenshot/mock of Slack thread
- 1 simple architecture diagram (SVG): controller → worker → Incident CRD → notifier
- 1–2 small code snippets:
  - `TARGET_NAMESPACES=...`
  - `AI_ENABLED=false`

### Optional assets (nice-to-have)

- Short GIF (5–8 seconds) showing incident progressing to “Analyzed” + Slack post
- A single “before/after” timeline graphic (manual triage vs RCA operator)

---

## 7) Technical plan (implementation approach)

### Recommended stack (simple, fast, credible)

Pick one and commit to it:

- **Static site**: Astro or Next.js (static export) + Tailwind or vanilla CSS modules
- Host: GitHub Pages / Vercel / Netlify

### Non-negotiables

- Performance: pass Core Web Vitals (no heavy JS on first paint)
- Accessibility: keyboard nav, contrast, reduced motion support
- SEO: proper headings, OpenGraph/Twitter cards, sitemap, canonical URL

### Tracking (minimal)

- Track CTA clicks + form submissions
- Avoid invasive trackers; keep it “infra buyer friendly”

---

## 8) Delivery plan (milestones)

### Phase 0 — Inputs (0.5 day)

- Confirm primary CTA destination (calendar vs email form)
- Pick brand palette + type
- Collect required assets (screenshots, diagram content)

### Phase 1 — UX + copy (1–2 days)

- Wireframe the single-page structure
- Finalize copy (hero, highlights, security, pricing, FAQ)
- Define component styles (buttons/cards/tabs/code blocks)

### Phase 2 — Build (1–3 days)

- Implement page sections
- Add responsive layouts (mobile/tablet/desktop)
- Add basic analytics events

### Phase 3 — Polish (0.5–1 day)

- Performance pass (image optimization, font loading)
- Accessibility pass
- Proof-link validation (docs links, anchors)

### Phase 4 — Launch (same day)

- Deploy
- Add to repo README (one link)
- Share to target communities

---

## 9) Acceptance criteria (definition of done)

- Page renders well on mobile + desktop; nav and CTAs work.
- Hero visual is real and legible; page does not feel templated.
- Security/privacy claims are specific and link to proof in repo docs/manifests.
- Pricing + pilot are clear and match `docs/marketing/PRICING.md`.
- Form/click tracking works; page meets basic performance/accessibility checks.

