# Landing page project plan (marketing site)

**Brand:** CloudExp  
**Product:** CloudExp Kubernetes RCA (working name)

Goal: ship a modern, credible landing page for **CloudExp’s Kubernetes RCA platform** that converts **startup/scaleup platform teams** into **paid pilots** and **support subscribers**, while remaining OSS-friendly and enterprise-trustworthy.

Non-goal: a full documentation portal (docs already live in `docs/`).

---

## 1) Target users, intent, and primary CTA

### Primary persona

- **Buyer**: Head of Platform / SRE lead at startup/scaleup
- **User**: on-call engineers in Slack
- **Core pain**: alert noise + slow triage + inconsistent RCAs + uncertainty about AI/privacy

### Primary CTA (above the fold and repeated)

- **Book a paid pilot**

### Secondary CTAs (for OSS trust + self-serve)

- **Quickstart install**
- **View on GitHub**
- **Read the Runbook**

---

## 2) Information architecture (single-page structure)

Order reflects buyer’s mental model:  
“What is this?” → “Can I trust it?” → “Will it fit my cluster?” → “What does it cost?” → “How do we start?”

### Header (sticky)

- **CloudExp logo + brand**
- Nav: Product · How it works · Security · Pricing · OSS · FAQ
- CTA button: **Book a paid pilot**

---

## 3) Hero section (first screen)

### Headline options

- **Turn Kubernetes incidents into clear RCAs in Slack.**
- **Explain Kubernetes failures in minutes, not hours.**

### Subheadline

**CloudExp Kubernetes RCA** automatically explains why workloads fail — using Kubernetes events, pod status, and bounded logs. Deterministic-first. Optional AI. Privacy-controlled.

### Primary CTA

**Book a paid pilot**

### Secondary CTA

**Quickstart install**

---

### Hero visual (must look real)

A realistic Slack thread showing:

- Incident title (deduped)
- “Likely cause” + confidence
- Evidence bullets (events + pod status + log excerpt counts)
- “Next checks”
- “Privacy mode enabled” badge (when `AI_ENABLED=false`)

---

## 4) Social proof strip (early trust)

- “Open source. Kubernetes-native. Runs in your cluster.”
- Replace fake logos with **technical proof points**:
  - bounded evidence
  - deterministic-first design
  - namespace-scoped operation
  - CRD-driven incident model

---

## 5) Problem → outcome

### Copy

- “Alerts tell you _something happened_. They don’t tell you _why_.”
- “On-call shouldn’t spelunk logs and events during an incident.”

### Outcome cards

- Faster time-to-understanding
- Deduped Slack-first triage
- Policy-driven privacy & AI control

---

## 6) Product highlights

6 concise feature tiles:

- Kubernetes-native Incident CRD as source of truth
- Deterministic classifiers for common failure modes
- Evidence packet: events + pod status + bounded logs
- Slack threads + optional PagerDuty / Alertmanager
- Namespace scoping (`TARGET_NAMESPACES`)
- Privacy mode (`AI_ENABLED=false`) + NetworkPolicy controls

---

## 7) How it works (diagram-driven)

1. Controller detects failures → creates/updates `Incident`
2. Worker gathers bounded evidence
3. Deterministic RCA + optional AI enrichment
4. Status updated + Slack / PagerDuty notification

Engineer trust link:
→ `docs/ARCHITECTURE.md`

---

## 8) Security & privacy (conversion-critical)

### Key trust points

- Deterministic-first: works with **AI disabled**
- AI is strictly opt-in (`AI_ENABLED=true`)
- Evidence is **bounded and redacted**
- Egress can be restricted using **NetworkPolicies**
- Works in **air-gapped / privacy-first clusters**

### Proof links

- `docs/RUNBOOK.md#privacy`
- `deploy/networkpolicies/`

---

## 9) Pricing (summary)

Mirror `docs/marketing/PRICING.md`, concise on page.

### Structure

- **Paid pilot / onboarding:** €2k – €7k (one-time)
- **Starter support:** €300 – €900 / month
- **Standard support:** €1.5k – €4k / month
- **Add-ons:** extra clusters, PagerDuty setup, security review, custom routing/playbooks

CTA: **Book a paid pilot**

---

## 10) OSS section (credibility + trust)

### What’s open source

- Core operator
- Deterministic RCA engine
- Incident CRD

### What’s paid

- Production onboarding
- Tuning & reliability setup
- Priority support
- Advanced routing & integrations

Links:

- Quickstart
- GitHub
- Runbook

---

## 11) FAQ (objection handling)

Include:

- “Do we have to enable AI?”
- “Will this spam Slack?”
- “What data leaves the cluster?”
- “Can we restrict egress?”
- “Does this replace Datadog / Grafana?”
- “What’s required to deploy?”

---

## 12) Final CTA block

**CloudExp Kubernetes RCA helps teams understand failures — not just observe them.**

CTA: **Book a paid pilot**

Short form:

- Name
- Email
- Company
- #clusters
- Slack / PagerDuty
- AI policy preference

---

## 13) Footer

- Docs
- GitHub
- Security
- Pricing
- Contact

License note + OSS attribution.

---

## 14) Brand positioning

**CloudExp builds AI-powered cloud automation and operational intelligence systems.**

This product:

> **CloudExp Kubernetes RCA**  
> _AI-powered root cause analysis for Kubernetes incidents._

---

## 15) Visual & UX principles

Design intent:

> **Serious infrastructure platform. Zero marketing fluff. Maximum trust.**

Avoid:

- playful SaaS visuals
- heavy gradients
- AI gimmicks
- buzzwords

Aim for:

- platform engineering tone
- SRE trust
- production-grade seriousness

---

## 16) Strategic advantage of CloudExp branding

Using **CloudExp**:

- gives immediate **enterprise credibility**
- supports **consulting + product monetization**
- avoids early brand lock-in
- enables **multi-product strategy**

Later, if the product explodes:
→ spin out brand cleanly.

---
