# NEXUS — Architecture Review Checklist

> Run this before accepting any new architectural idea — into the
> Foundation or into a Design document. This is a process, not a design
> document itself.

- [ ] **Does it violate a Principle?** (`ARCHITECTURAL_PRINCIPLES.md`)
      If yes — stop. Principles are frozen; this needs an ADR, not a
      workaround.
- [ ] **Does it contradict an existing Decision?** (`DECISION_LOG.md`)
      If yes — it must *supersede* that decision explicitly (a new,
      cross-referenced entry), never silently override it.
- [ ] **Does it introduce a genuinely new pattern**, or can an existing
      one (Provider, Policy, Resource, Action, Reconciliation, Event)
      already solve it?
- [ ] **Is this actually architecture** — or is it implementation,
      product, or UX detail that belongs in a Design document instead
      of the Decision Log? (The Deployment Wizard and AI Repository
      Scanner are the reference example: real ideas, wrong document.)
- [ ] **Does it use a Glossary term correctly**, or does it need a new
      entry — with a Canonical Identifier — added to `GLOSSARY.md`?
- [ ] **Does it change the AKB's summary?** — specifically the five
      load-bearing decisions or the mental-model walkthrough in Section
      4. If yes, update the AKB in the same pass; don't let it drift out
      of sync with the Decision Log.
- [ ] **Still uncertain?** Write it up as an entry in `OPEN_QUESTIONS.md`
      or a proposed ADR — don't decide it inline in a Design document.

**Rule for any new Design document (starting with Core Resource Model):**
it may not invent new concepts. Every object it uses must already exist
in the Glossary or Decision Log. If the author discovers a genuinely
missing concept mid-document: stop, propose it as an ADR, and don't
silently introduce it.

---
