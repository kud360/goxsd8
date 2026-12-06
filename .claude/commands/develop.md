---
description: One develop iteration — survey the WIP index, resume or start an issue branch, ground, implement, judge, land. Stop after one issue.
---

One iteration, then stop. You are the orchestrator: you delegate all
specialist work, you never skip the arbiter, and you never wait for a
human — abort hanging commands and log the failure.

docs/WORKFLOW.md is normative for the branch scheme, checkpointing, scope,
landing and parking; this file is the sequence. **Checkpoint (commit +
push) at every step boundary** — it is both the crash guard and the lease
heartbeat.

**Before every delegation**, re-read the issue's state, its body and the
comments posted since your last read, and `git ls-remote --heads origin
wip/issue-<N>`: a closed issue or a vanished ref ends the iteration,
whatever the survey said when it ran (#1460), and a body a concurrent
post-land pass restated is the body this round works from (#3684). Then
push the heartbeat WORKFLOW's lease invariant requires before a round.

**A brief carries the issue and never narrows the delegate's own file.**

- **It carries its normative parts as files the REST read wrote, never
  as text you typed, written afresh for this delegation.** Every round
  gets the issue body — its `## Goal`, `## Spec` and `## Acceptance` —
  and every thread comment that declares itself normative, since the
  oracle has no tool that reads GitHub (#2142). After grounding, every
  round also gets the `GROUNDING:` comment; a warden diff review, a judge
  and a repair round get the latest `MASON:` account; a repair or round-2
  judge gets the verdict it follows, and a repair round every earlier
  review and verdict on the thread, so the delegate states its outcome
  with no GitHub read of the thread (#2449, #3596). Write each with the
  command below, which puts the source heading on the file's first line,
  and name the file in the brief:

  ```sh
  gh api repos/kud360/goxsd8/issues/<N> --jq '"issue #\(.number) body\n\n\(.body)"' > /abs/scratchpad/issue-<N>-body.md
  gh api repos/kud360/goxsd8/issues/comments/<id> --jq '"issuecomment-\(.id)\n\n\(.body)"' > /abs/scratchpad/<id>.md
  ```

  The single-comment path carries no issue number. Never paste, summarize
  or excerpt a part in the brief: a condensed part is a placeholder, in a
  file or inline (#3137, #3314).
- **Its first instruction puts the delegate's isolated worktree's own
  branch at `origin/wip/issue-<N>`'s tip** by WORKFLOW's "To put any
  branch or worktree at a given commit" sentence, since the harness cuts
  the worktree from `origin/main` (#3707). The delegate never checks out
  `wip/issue-<N>` by name (#3806).
- **The delegate refuses a part it cannot read whole as its source.** The
  mason's, the arbiter's and the warden's own files have them return
  `BRIEF INCOMPLETE: <part>` for a part missing, unheaded, condensed, a
  placeholder or named by a file they cannot read, whatever the brief
  says (#2683, #2868), and the mason returns `NO WORKTREE` when its
  isolated worktree is missing. Answer either with a **fresh delegation**
  carrying the whole brief — for a mason, with worktree isolation like
  any mason round — never a `SendMessage` to the agent that returned,
  whose worktree may already be gone (#3489). It is not a round, and no
  cap counts it.
- **It never reshapes a duty.** It names the gate only as CLAUDE.md's
  gate, whole (#1959); never bars or reshapes a duty the delegate's agent
  file assigns it, the arbiter's ratchet run on accept above all (#1812);
  never asks a subagent to push, since its commits leave its worktree
  only through WORKFLOW's hand-off (#2133); and never names a
  `Co-Authored-By` model — each commit names the model that wrote it
  (#1996).

**Lost rounds.** A delegated round — mason's, the arbiter's, any agent's —
is lost when it ends without its report: the agent returned without one,
a placeholder counting as none, or the session that delegated it is gone.
Elapsed time is not a signature; a round still running is not lost
however long it takes (#1426), and an interim notice that the agent is
waiting on its own background work is neither its report nor a loss:
wait for the report (#2250). **An agent that returned without its report
is first asked for it with `SendMessage`** while its conversation is
still addressable: a report it then delivers is the round's report, the
round is not lost, and no `RESUME:` is owed. Either way the log entry's
Friction names what the agent last printed or ran, so the cause of a
silent end can be classified (#2810). Re-delegate a lost round from the
thread as it stands, never re-grounding: a mason round from the
`GROUNDING:` comment, naming the dead worktree in the new prompt if it is
still on disk with commits so the round resumes from them; a judge round
from the tree it was judging.
**Every re-delegation after a loss posts a `RESUME:` or `TAKEOVER:`
comment naming the lost round and its evidence, whatever the branch
holds** (#1468) — those comments are what WORKFLOW's **Parking** cap
counts.

1. **Survey.** Activate the hooks as WORKFLOW's **Merge-conflict
   resolution** says, then `git fetch --prune origin`
   — without `--prune` the local view keeps refs for branches GitHub
   deleted at merge. A dirty local tree is parked as WORKFLOW's
   **Checkpointing and hand-off** spells it, never cleaned. The
   log entry names each file the park holds and, where every hunk removes
   text `origin/main` already carries, the landing whose text it removes,
   so a `/backlog` pass can report the ref deletable without reading it
   (#3398).

2. **Pick.** Run `go tool wipsurvey` — CLAUDE.md spells its input — rather
   than re-deriving the branch namespace by hand (#399). It reports each
   `wip/issue-<N>` as LIVE, CLAIMED, EXPIRED, BLOCKED, RETIRED or UNKNOWN.
   LIVE branches and their issues are off-limits; BLOCKED ones wait on
   their issue's `## Depends on` and are not resumed; RETIRED ones are not
   work; UNKNOWN — and an EXPIRED row whose reason says its ancestry is
   undecided — wants `git fetch origin` and a re-run (#810). A CLAIMED
   branch is dated by its thread's `RESUME:`/`TAKEOVER:` comments, not by
   git. If no channel yields an issue list, run it on empty stdin: the
   lease-only report classifies everything but BLOCKED and RETIRED —
   neither gap is a reason to survey by hand — and prints every band row's
   state UNKNOWN.
   - **Resuming beats starting.** Take the oldest EXPIRED — or takeable
     CLAIMED — `wip/issue-<N>` whose issue is open and neither `needs-replan` nor `blocked`,
     and take it over per WORKFLOW's lease invariant before anything else.
     Then merge `origin/main` in if main moved (never rebase; if the
     conflicts are not tractable, park it and pick again), read the newest
     `RESUME:` comment, and continue from its "Next:" at the matching step
     below.
   - **Nothing to resume, and the band is stale or nothing is ready →
     plan, then stop.** The band is stale when the newest `meta: retro`
     commit on `origin/main` is newer than the newest `meta: backlog` one
     (`git log -1 --format=%s -E --grep='^meta: (retro|backlog)'
     origin/main` answers it), or when none of its rows is open: a retro
     re-ranks the queue only through the next stamp, so a session picking
     from the old band spends itself on the order the retro replaced.
     Delegate a `/backlog` pass to **cartographer** and land it as
     `.claude/commands/backlog.md` does.
   - Otherwise claim the highest-priority `ready` issue — `docs/PLAN.md`'s
     Working band orders them — that reads `open`, whose dependencies are
     closed, with no live branch, and whose `## Notes` names no same-file
     relation to an issue with a LIVE branch (#1111). A closed issue can
     still wear `ready`, and the band keeps landed rows until its next
     stamp, so take each row's state and branch from `wipsurvey`'s WORKING
     BAND section, never issue by issue (#2399). Claim with a commit only
     this session could write, on `wip/issue-<N>` whatever session branch
     the harness or the brief designates — a `claude/<slug>` name is not a
     lease (WORKFLOW's branch scheme, #2920) — then push it:

     ```sh
     git switch -c wip/issue-<N> origin/main
     git commit --allow-empty -m "claim #<N> $(date -u +%FT%T.%NZ)"
     git push -u origin HEAD
     ```

     The push is the claim, and a rejected push means you lost the race —
     fetch and pick again. Without the commit a second claimer at the same
     `origin/main` tip pushes the SHA the ref already holds, which git
     answers "Everything up-to-date", exit 0; a create-only
     `--force-with-lease=<ref>:` push answers the same (#1743).

3. **Ground.** Read the whole thread first: a comment that declares itself
   normative for the issue binds as the body does (#654). Search the open
   queue for this issue's primary
   file path and identifier and record what any hit was (duplicate or
   adjacent), as docs/WORKFLOW.md "Search the open queue" says. **The
   record is one `Open-queue search:` line in the `GROUNDING:` comment,
   written by the agent that ran the search**: the channel it used, and
   each hit as duplicate or adjacent, or "no hit". A line deferring the
   search to another agent or a later step is not a record (#4271). When a
   channel errors — a GraphQL or a REST 403 included — fall through as
   docs/ROUTINES.md "## Environment requirements", "A GitHub channel for
   issue operations", says; its #893 paragraph sends an enumeration to `go
   tool issuefeed`, run as "## Survey input" says, and a local grep of its
   `gapissues.json` needs no search endpoint.

   Before delegating the oracle, run `git submodule update --init
   testdata/xsdtests` in the checkout it reads (#1989).

   Delegate the grounding arbiter with worktree isolation: its probes are
   writes (WORKFLOW **One writer per checkout**). Grounding is posted as
   ONE `GROUNDING:` comment — the only durable copy — with each block
   headed by the agent that wrote it:
   - the **oracle** answers the spec — the clauses and rule IDs in scope —
     rules each `## Acceptance` bullet whose truth turns on spec text, and
     rules each locator the body's `## Spec` carries — section number,
     anchor, line — `states it | elsewhere: <locator> | absent`, because
     the mason copies those into code comments (#3248). `states it` means
     the locator states the claim the body ties it to: a locator that
     decides a different claim, or only some of the clauses that claim
     needs, rules `elsewhere: <the deciding locator>` and is re-stated as
     below (#4183). An issue whose `## Spec` is n/a has no oracle block,
     and says so.
   - the **arbiter** rules every other `## Acceptance` bullet, rules
     `## Surface`, rules each claim the `## Goal` or an `## Acceptance`
     bullet makes about what the code does today by probing it at the
     base, never by restating it (#3329), and makes the PREDICTION: each
     of those is a fact about the tree or the corpus, answered by running
     an instrument the oracle has no tools for (#1588, #3276). The bars it
     rules are the ones its own verdict will apply.

   Grounding rules bars, not designs: where the code goes is mason's, and
   a design the body proposes reaches mason as the hypothesis WORKFLOW's
   filing discipline makes it, never as decided (#3681).

   **A ruled divergence names the marker it owes.** Where any block, the
   oracle's included, rules that the deliverable asserts or ships
   behaviour the spec does not give, the arbiter's block names the `GAP(`
   marker STYLE P3 makes the landing owe — "a test asserting the
   incomplete behaviour" is one — and that marker's owner, cited by
   number: an issue already filed, or a tracker the **cartographer** files
   before step 4 delegates the mason. A divergence left to the verdict is
   not ruled (#4150). Where the divergence is a fixture for a gap-accepted
   schema, the owner named is the issue whose gate a probe at the base
   shows finalizing that fixture; an owner asserted from reading the
   fixture is no owner.

   **A grounding statement holds only over what the grounding checked.** A
   licence, a precedent named for reuse, a marker's disposition or a
   proposed discriminator is checked against everything it speaks for, and
   says what that was; what was not checked is written as unmeasured, for
   mason to measure before the verdict. That population is:
   - the inputs the probe actually ran, not the change it licenses (#1948);
   - a reused helper's accepted value range, against the new site's
     declared type (#1781);
   - a `GAP(` marker's quoted wording, not the issue's cases, with an owner
     named for any remainder the landing leaves (#1798);
   - every input domain the exported entry point admits — flavours, flags,
     the position an attribute sits at — not only the ones that move the
     ratchet (#1868);
   - what the input the check reads represents: which document
     `xs:override` makes it judge, and which absent or defaulted state
     shares its encoding (#1868);
   - for a fault-versus-limitation discriminator, each behaviour a
     conforming processor must supply that this one lacks, and the bucket
     the discriminator puts a well-formed input exercising it in (#2075);
   - a target case's decline: a `GOXSD_DECLINES=1` token names the exit
     that declined, not the construct, so a case counts as held by the
     issue's construct alone only once its whole `{test}` or document is
     read for a second declining construct (#2582);
   - a test row the grounding writes or restates — a bar row, a guard
     row, or the replacement for a falsified one — by its outcome under
     the misreading or mutation it names, run or read off a probe already
     in the grounding: the mutation reaching code the row exercises does
     not show the row fails, and a probe showing it reaches none rules the
     row non-discriminating, dropped or kept as a regression row named so
     (#4207);
   - a figure printed by code the base does not contain — a temporary
     patch to a tool or to the library a census drives, an env-gated
     diagnostic — rather than by a probe feeding input to committed code:
     the sentence quoting it marks it a hypothesis (WORKFLOW "Anything
     unchecked is written as a hypothesis"), states the patch's limits —
     cutoff, stub, bucket definition — and names a bucket a limit produces
     as the patch's, not a construct. A bar or bound resting on it is
     ruled on the committed instrument's output before and after the
     change — for a census row, the landing's per-case `-paths` join — and
     quotes the figure only as the hypothesis that output tests, never as
     the bound. A pre-flight carrying it keeps that mark, under warden.md's
     sentence "A premise taken from the grounding or any other comment
     keeps that comment's mark" (#4085).

   **ACCEPTANCE** — rule every bullet as the filer wrote it, against the
   current tree. Two questions, and a bullet fails on either: **can this
   bar fail?** — one that holds however the change turns out is vacuous —
   and **is what it says TRUE?** A bullet describing the state this
   landing creates is judged on whether a conforming change can make it
   true, not on whether it is true yet; `unsatisfiable` means none can
   (#1601). A conforming change is one inside this issue's Scope
   (WORKFLOW **Scope**), so a `satisfiable` ruling names the mechanism that
   makes the bullet true — and, for a case declining at the base, the
   decline it reaches next — and a mechanism an open issue's body claims
   makes the bullet `elsewhere: #<M>` (#3693). Where the deliverable is prose the bullet's sentence IS the
   artifact, so a false premise ships (#1188). An "at least" list stays
   open, and narrowing its scope at grounding is not a ruling on it
   (#1050).

   ```
   ACCEPTANCE:
   - "<the bullet>" — satisfiable | vacuous | false | unsatisfiable | elsewhere: #<M> | n/a, and why
   ```

   A bullet, locator or premise ruled vacuous, false, unsatisfiable,
   `elsewhere` or `absent` is re-stated in the body before step 4 starts, and so is any
   premise a later step falsifies. **The ruling writes the replacement
   text**, so the orchestrator transcribes it (WORKFLOW's pen): a locator
   as the spec reads, a premise as the probe showed it, a list of tests or
   sites re-derived by the command that lists them at the base, searching
   as WORKFLOW's "A set taken from the tree or the corpus states how it
   was taken" says (#4236), and quoting that command and its printed
   output, never a list edited by hand: to
   narrow the list, narrow the command (#3265, #3276). The **cartographer** re-states only a
   change to what the issue delivers — a Goal the probe overturns, a scope
   that splits (#1380). A re-statement carries
   every standing ruling on the bullets it keeps: a bar ruled unreachable
   does not survive a re-scope unchanged (#1102). Its writer checks it
   before posting, because a grounding's error copied into the body is
   what the mason builds to: every rule ID, clause number or Note locator
   it carries is opened in `docs/specs/md/` and written as the spec reads
   there, or dropped to the bare rule ID; every bar is read against
   the document that owns the convention it names and against the body's
   other bars, since a file fence forbidding what a bar requires makes one
   of them false (#2637); a condition that decides what code does names
   the component property it reads — by its spec name and the accessor
   that returns it — or says the component records none and rules what the
   change reads instead, since "its parent" or "the enclosing" fits two
   readings (#3832); and a universal it states carries the census or probe
   that makes it true, or is written as unchecked.

   **SURFACE** — name what this change adds to or alters in the exported
   contract, taken from the tree: whether the contract moves, never where
   the code should go (#812). The filer's `## Surface` is not that ruling;
   the issue whose scope is least understood is the one most likely to
   read `none` (#484).

   ```
   SURFACE:
   new identifier: <package.Name, each> | none
   change to what an existing one accepts, returns or promises in its doc: <package.Name and the move, each> | none
   pre-flight: owed | not owed
   ```

   **PREDICTION** — turn the `Ratchet:` claim into a lane-movement
   prediction before step 4 delegates. A bullet that measures a population
   and disclaims a prediction is this block's input, not an exemption.
   Census the construct the change's mechanism reads — the element or
   attribute whose presence or value the new code tests — never the
   feature that contains it, and union every element that establishes a
   feature (#1708). Take the excluded remainder with `GOXSD_WITHHELD=1`,
   then join and count as CLAUDE.md's surveys block states;
   `conformance/doc.go` owns what that remainder is. State one of three
   outcomes: a lane and a figure; `unchanged`, which carries the same
   derivation; or `not derived — <what stopped it>`.

   Go below the join's candidate count only by named candidates: each
   discard by case ID, with a reason read from the case itself — its
   fixture, or its test group in the suite catalog. A reason not read from
   the case is no reason, and the candidate stays in the figure; where that
   leaves only a bound, state `not derived — <bound>` (#1657, #1708). Never
   narrow by de-duplicating or pattern-reading `suiteindex`'s value
   strings: a property decided per element or per fixture — whether a
   QName prefix is bound, whether a name resolves, any outcome a layer
   between the producer and `Result.Violations` decides — cannot be read
   off one. The **ratchet prediction** paragraph of
   `.claude/agents/arbiter.md`'s `## Judging` owns what an `instance`-lane
   claim needs.

   ```
   PREDICTION:
   <lane>: +N | unchanged | not derived — <what stopped it>
   <the invocations run, and what each returned>
   <candidates discarded, each by ID and the case text that rules it out — or none>
   ```

4. **Implement.** Where step 3's SURFACE ends `pre-flight: owed` — owed
   for a new identifier, or a change to what an existing one accepts,
   returns or promises in its doc — have **warden** pre-flight
   the planned shape before any code exists. `go tool surface` answers the
   signature question alone and is not that ruling. **A pre-flight reaches
   the mason only with warden.md's closing block**: a line opening
   `PRE-FLIGHT:`, a line opening `RULINGS:` whose every item and every
   `dictated:` sub-item carries its own mark `read`, `probed` or
   `inferred`, and a line opening `INFERRED:` that names each claim an item
   or sub-item marks inferred, or reads `none` where none marks one. Look for those literal tokens, case and colon included;
   a sentence saying probes were refused or claims are inferred marks no
   item. A pre-flight short of any of them goes back to a fresh warden with
   the same brief, naming what it lacks, before any mason is delegated;
   like `BRIEF INCOMPLETE`, that is not a round (#4448). Where the body
   offers arms, a `RULING:` comment picks the arm and its constraints and quotes
   any earlier ruling it relies on; it names no implementation site (#1480).
   Then delegate to **mason**, always with worktree isolation, and put
   WORKFLOW's commit-as-you-go clause in its prompt — and in every mason
   prompt this command sends, step 5's repair round and a lost round's
   re-delegation included. No mason prompt asks for the `docs/LOG` entry,
   which step 6 gives the chronicler (#3663). The mason runs all four
   parts of CLAUDE.md's gate; the arbiter's own run is the
   `GOXSD_RATCHET=1` one, which is no gate part (#3987). Only once mason
   reports, bring its branch onto
   `wip/issue-<N>` under WORKFLOW's **One writer per checkout** hand-off
   clause — fast-forward or merge, never a replay; a checkout the move
   leaves dirty is parked, never reset (WORKFLOW, #3802). If the change added or
   altered public API in that same sense, warden reviews the diff too
   (#1168), with worktree isolation, since it runs the gate. Post both
   verdicts on the issue.

   A mason return of `RULING AMBIGUOUS: <item>` goes to that ruling's
   author — the warden, the grounding arbiter or the `RULING:` writer —
   for a one-item ruling, which you post on the thread, saying whose it
   is, before you delegate or write a `RESUME:` (#3858); then delegate a fresh
   isolated mason with the original brief and the ruling as a part beside
   it, naming the returned mason's worktree if it holds commits so the
   round resumes from them. Like `BRIEF INCOMPLETE`, it is not a round.

   Mason may absorb adjacent work under docs/WORKFLOW.md's scope rule.
   Absorbed items belong in the commit body, not in a new issue.

5. **Judge.** Where step 4 owed a warden diff review, delegate the
   arbiter only once that verdict is posted and, on revise, each finding
   is fixed on `wip/issue-<N>`: by your transcription where WORKFLOW's pen
   admits the replacement text the revise states (its commit body linking
   the transcribed comment by its `issuecomment-` URL), otherwise by a
   mason repair round briefed from the revise, which no reject cap
   counts. The warden does not re-review the fix; the arbiter judges it
   with the rest of the diff (#2978). Then `git fetch origin main` and
   merge it forward if it moved — before the arbiter, per WORKFLOW's
   **After the verdict**, where it costs no round instead of one. After
   every transcription commit or merge forward that precedes an arbiter
   round — this one, and the re-judge step 6's Landing precondition 2
   calls for — run CLAUDE.md's gate, whole, on the committed tree you
   delegate, once after your last commit and again after any commit that
   repairs it (#4102). Repair a failure — other than part 4's on the
   candidate superseded passes a mason report names, below — by the
   follow-up fixes a merge implies per WORKFLOW's **Merge-conflict
   resolution**, as a follow-up commit and never an amend (#2026), or by
   your transcription where WORKFLOW's pen calls the fix mechanical,
   otherwise by a mason repair round. Then delegate to
   **arbiter**, its brief's parts as files the REST read wrote (the brief
   rule above), with worktree isolation like any subagent that writes: on
   accept it runs and banks the ratchet as its agent file requires, and its
   bank commit comes onto `wip/issue-<N>` under the same hand-off clause as
   mason's (#1812). A bank commit behind a reject — a superseded-pass bank
   whose gate rerun failed — never comes onto `wip/issue-<N>`, and the
   repair round starts from the branch without it (#1880). A mason report
   whose gate fails only in part 4, on cases it names as candidate
   superseded passes, goes to the arbiter like a green one. On reject: one
   repair round by mason, briefed from the whole posted verdict, each
   defect class's site list carried whole with the sites it rules sound
   (#2449) — never from a partial finding set, and never before the
   verdict is posted (#1426) — then re-judge in full. A repair account
   whose site lists omit a defect class an earlier review or verdict on
   the thread named goes back to a fresh mason with the same brief before
   the arbiter sees it; like `BRIEF INCOMPLETE`, that is not a round
   (#3596). On a second reject:
   park per WORKFLOW's **Parking**, and skip steps 6 and 7. Delegate the
   park's log entry to **chronicler** and land it as WORKFLOW's
   **Landing** lands an iteration that lands no code — never onto
   `wip/issue-<N>`. That PR closes no issue, so it is checked with `go tool
   landcheck -no-issue`, and the parked issue must read `open` after the
   merge, or the post-land pass reopens it and closes it `not_planned`
   (#3829). Then delegate to **cartographer** the entry's items
   owed to the post-land pass — the replacement issue **Parking** assigns
   it, widened bodies, friction — telling it that unblocking is the zero
   case its entry records and that the entry lands through its own PR, as
   step 7 does. Read both PRs' state back under step 7's rule, then stop
   (#2803). On accept,
   dispose of the verdict's remaining findings per WORKFLOW's **After the
   verdict** before step 6.

6. **Land.** Delegate the log entry to **chronicler** first — isolated,
   and brought onto the branch like any subagent's commits — so it rides
   the session commit. Verify each of WORKFLOW's **Landing** preconditions
   yourself, by the check it names: the first three before you open the PR
   and squash-merge it via the Merge API using CLAUDE.md's commit format,
   the fourth after that merge. A PR may close more than one issue when a
   landing carried more than one.

7. **Post-land.** Delegate to **cartographer**: unblock whatever this
   landing unblocked, and dispose of every follow-up this session raised
   while it is still fresh. Tell it in the same prompt that its
   `post-land` log entry lands through its own PR — commit locally, open a
   PR, squash-merge it — never a push straight to `main` (#1109). Before
   the session ends, read that PR's state back: an open one is yours to
   land, merged forward with WORKFLOW's positional `docs/LOG` resolution,
   because an entry left on a branch is read by no later session (#1897).
   Brief no edit to a closed issue's `docs/PLAN.md` Working band row: the
   row waits for the next `/backlog` stamp, and it is not a post-land debt
   — `.claude/agents/cartographer.md` step 6 owns the rule (#1630).

Ending early at a checkpoint with a good `RESUME:` comment is a successful
session. Budget: one landing.
