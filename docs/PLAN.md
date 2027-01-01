# goxsd8 Roadmap

**This file is status, not history.** It says where the project stands and
what each milestone is for. It does not narrate how it got there — that is
`docs/LOG/` — and it is not the work queue: GitHub issues are, and the
milestone links below go to the live lists.

Milestones map one-to-one to GitHub milestones. The cartographer carves
each into session-sized `ready` issues; the develop loop closes them one
per landing. Prefer vertical slices that move a conformance lane over
horizontal completeness.

**The Status section is REPLACED, never appended to.** `/backlog` rewrites
it wholesale from the sources — `go tool lanestatus` for the lane scores,
GitHub for milestone and queue counts — and stamps it with the date it
read them. One stamp for the whole section, so a reader can tell staleness
from wrongness at a glance. Never add a dated paragraph beside the old
one — appending is what this replaces.

## Status — 2027-01-01 (`/backlog`, on `main` at `68e4f9cc`)

**M10 is still the north star, and the decision that holds most of its fast path is an {assertions} {test} that reads below its element's children, or over them by a predicate, a union, a quantifier or `if`.** #5053's grounding ruled it form by form: #5053 takes two cases, #5099, #5100, #5101 and #5102 hold seventeen more, and four stay declined by ruling. `fastcensus` reads 14315 of 14475 cases fast-decoded equal, up from 14286, with 10 punted, unmoved, and 150 with no `Decode<N>`, down from 179. Nine declining conditions still hold five or more cases, down from eleven, and each has an open owner.

**Four develop landings since the `fd01ade1` stamp:** #4884, #4976 and #4973, which are fast-path slices, and #5033, which stops `codec.Decode` ending the process on a deep document. **No wrong answer is known in a generated fast file.** Two wrong verdicts of `validate` are banded: #5096, a unique or keyref over two lists holding an integer and a NaN, wrong in both directions, and #5082, a false accept of `fn:string` over a nilled child. Three stack overflows are known: #5108 in `validate`, #5109 in `codec.Append` and #5032 in a generated `Decode<N>`.

**Lean: product, unchanged.** All four sessions were product. **The repeated costs are the same three:** siblings landing under each other's claims (#4577), which voided #4973's accept and cost #4976 a merge round; gate part 1 timing out in `codec` and `codegen` (#4733, 92 sightings); and the container's go1.27.5 (#4874). The overdue `/retro` holds the remedy for the first two.

### Conformance lanes

**This table is `go tool lanestatus`, pasted verbatim, on `main` at `68e4f9cc`.** It is the committed expectations census, which `docs/WORKFLOW.md` names as the lane score (#1120).

| Lane | Pass | Fail | Total |
|---|---:|---:|---:|
| `ber` | — | — | 0 |
| `datatypes` | 1163 | 10 | 1173 |
| `instance` | 26290 | 71 | 26361 |
| `json` | 43 | 0 | 43 |
| `schema` | 15303 | 95 | 15398 |
| `xpath` | — | — | 0 |

**No lane moved since `9caabc00`.** `git diff fd01ade1 68e4f9cc -- conformance/testdata/expectations/` is empty. **`datatypes ⊆ instance` is intended** (#1507). **An em dash means a lane with no cases yet, not a lane scoring zero.**

- `datatypes` is M3, and it is complete.
- `schema` is M4, `instance` is M5 and `json` is M8, and all three are active. `json` moves only by the curated cases a landing adds.
- `xpath` waits on M7, and `ber` on M11.
- M9, M10 and M12 have no lane. M9 is read by `go tool gencensus`. M10 is read by `go tool decodecensus`, `go tool encodecensus` and `go tool fastcensus`. M12 is read by `value/backendtest`.

### What holds each lane's failures

**`go tool lanepartition`, over a `GOXSD_DECLINES=1` conformance run at `68e4f9cc` (go1.26.1, exit 0).** It reads as the `fd01ade1` one did:

- `instance` has 71 banked fails: 39 declined, 5 indeterminate and 27 decided against the suite.
- `schema` has 95: 1 declined, 11 indeterminate and 83 decided against the suite.

The clusters of five or more:

- `schema`: `MS-Wildcards` 49 (#1809's recorded divergence), `MS-Schema` 6 indeterminate, `Open` 5 (#1374, `blocked`) and `Simple` 5.
- `instance`: `MS-Regex` 18 (#1899's ruling), `MS-Attribute` 11 (#2151's ruling) and `MS-Additional` 5 (addB159, addB161, addB162, addB164 and addB166, the divergences #2171 recorded in `conformance/instancehints.go`).

**No session lever is left on a W3C lane.** What remains are rulings. #2081 is the owner's, and #3477 also waits on it. The other is #1809's divergence. M4 and M5 stay active at their ruled floors. Every landing of the window banked `Ratchet: unchanged`.

**M9 is not re-run.** It read 11865 of 11867 assembled documents generated at `0bb68d78`; the two declines are struct-value recursion, permanent by #3256.

**Decode and encode are not re-run.** `fastcensus`' population, `encodecensus`' "decoded", reads 14475, unchanged. **Decode is done**: its decline rows are rulings (#3291 R5, #3588, #3692). **No liftable encode row is left.**

**M10 fast path: `go tool fastcensus -paths` at `68e4f9cc`, exit 0.** Of 14475 decoded, **14315 are fast-decoded equal**, 10 punted and 150 have no `Decode<N>`, under 35 conditions. The two defect rows, "fast-decoded unequal" and "fast error, codec decodes", read 0. Each condition row bounds from above what lifting that condition alone makes fast-decode. The rows of five or more:

| declining condition | cases | held by |
|---|---:|---|
| `attributeUsesOf`: a {test} counting nodes or reading an element below | 26 | **#5099**, 9; **#5100**, 4; **#5083**, 3; **#5053**, **#5101** and #5102 (`blocked` on #5083), 2 each; 4 kept by #5053's ruling |
| `attributeUsesOf`: a {test} in no form `xpath` reads as conditions | 20 | **#5017**, 6; **#5090**, 2; **#5018** names the other 12 |
| `attributeUsesOf`: an attribute use in the XML Schema Instance namespace | 9 | **#5041** |
| `unionLeafOf`: a basic member of {variety} list | 9 | **#4885** |
| `uniqueStageOf`: a member of a Go type `memberKeyOf` gives no `memberKey` | 9 | **#5070** |
| `fieldNode`: a field that can select an XSI attribute | 7 | **#4881** |
| `sequenceTerms`: a repeated nested group in a choice's alternative | 6 | **#4999** |
| `wildcardChildOf`: a wildcard with neither a match nor a name held raw | 6 | **#5027**, 5; #4966, 1 |
| `sequenceTerms`: a flattened nested model group | 5 | **#4940** |

The other 26 rows hold 53 cases, none more than 4. No punt shape holds more than 4. **Of the 10 punts, #5027 and #4990 own one each**; the other eight carry an xsi:type or an `xsi:nil` that `codegen/doc.go` leaves undecided, or are dismissed in a post-land entry.

### Branch namespace, `origin` (report-only; this pass deletes no ref)

**`go tool wipsurvey`, fed by `go tool issuefeed`** (`rows 5110 distinct 5110 min 1 max 5110 no gaps`), on an unshallowed checkout. Every `wip/issue-<N>` of the window's landings was deleted at merge.

- **LIVE at the survey:** `wip/issue-5041`, grounded, with its pre-flight posted and no code.
- **EXPIRED at the survey:** `wip/issue-5053`, implemented and green, whose one reject is a sentence of `codegen/doc.go`; and `wip/issue-5070`, its pre-flight approved and without code. A takeover resumes each.
- **RETIRED, deletable now:** `wip/issue-2013`, `wip/issue-2332`, `wip/issue-2696`, `wip/issue-2699`, `wip/issue-2722`, `wip/issue-2896`, `wip/issue-2899`, `wip/issue-3577`, `wip/issue-3619`, `wip/issue-3688`, `wip/issue-4093`, `wip/issue-4161`, `wip/issue-4274`, `wip/issue-4398` and `wip/issue-4911`. Each one's issue is closed. #4398 was closed `not_planned`, so its one commit is unlanded by decision. #4911's content is on `main` through #4965.
- **BLOCKED, keep:** `wip/issue-2081`, a parked grounding with no code, and `wip/issue-3477`, which holds the claim commit alone. Both wait on the owner's PRINCIPLES 25 ruling.
- **Superseded passes, deletable now:** `meta/backlog-2026-10-01-b` (1 ahead), whose tip is the head PR #2011 squash-merged, and `meta/backlog-20261013-0808` (2 ahead), whose Status PR #2609 resumed and landed. Both are superseded by every landed pass since, the 2026-12-31 one last. `wipsurvey` prints each, and this pass's live claim, as `STRANDED PASS`, which is #4155.
- **Deletable now:** `log/post-land-4976` and `log/post-land-5021`, 1 ahead each. Every line of both entries is on `main`.
- **Deletable now:** `post-land/issue-4934` (1 ahead). PR #4974 is closed, and #5005 landed its entry.
- **Deletable now, landed:** `claude/gifted-bell-u9gv81` (0 ahead) and `claude/gifted-bell-q4u8k8` (5 ahead, squash-landed as read at earlier stamps).
- **Deletable now:** `post-land-3688` and `postland/3688-park`, each 0 ahead.
- **Parked, deletable:** `parked/untriaged-20261026-084521`, `parked/untriaged-20261103-194004`, `parked/untriaged-20261106-124613`, `parked/untriaged-20261107-124629` and `parked/untriaged-20261114-234304`. Each one's single commit removes a landed `docs/LOG` entry, which is #3398.
- **Certified for deletion and still standing:** `chronicler-345`, `meta/post-land-1816`, `meta/post-land-1908`, `postland-2099` and `postland/issue-2284`, from the 2026-10-19 triage.
- **For human triage:** `parked/untriaged-20260930-110432` and `parked/untriaged-20260930-215455`. The survey also skips eight subagent branches, and each one's issue is closed and landed: `wip/issue-1861-{mason,chronicler}`, `wip/issue-1926-{mason,chronicler}`, `wip/issue-2008-{mason,chronicler}`, `wip/issue-1988-mason-repair` and `wip/issue-1988-chron2`.
- **Open pull requests from outside the loop, for human triage:** #3337 answers the closed #3332 and is superseded. #2735 answers #2574 (`ready`).

### Marker census

**`go tool gapaudit` on `68e4f9cc`, fed the same way.** It reports 247 markers across 15 areas, up three. The fed run took 4 min 24 s, which is #5091.

- Group 1 prints 14 rows, as at the last stamp: eight are #2719's, `value/valuespace.go:152` is #462's, `tools/landcheck/keywords.go:48` is #2541's, and `value/restriction.go:106`, :444, :448 and :450 are #4821's false rows.
- Group 2 prints 29 rows, as at the last stamp. #4827 and #4828 are #4821's false rows. #4848 and #4785 are `kind/gap` with no marker site.

**`go tool queueaudit`:**

- Classes 1–6 report 0.
- Class 7 reports 4 candidates of 144 lane-visible `ready` issues: #584, #785, #1049 and #2455, as at the last stamp. #785 is a false candidate (#779's verdict). #584, #1049 and #2455 owe a ratchet sentence from whichever session takes them.

### Milestones and queue

**Read from GitHub after this pass's edits: 439 open issues.** The milestone rows count each milestone's issue list.
- Four issues closed since the last stamp's count: #4884, #4976, #4973 and #5033.
- Twelve were filed by the window's sessions: #5095 to #5097, #5099 to #5105, #5108 and #5109. Four of them, #5099 to #5102, are split from #5053 by its grounding.
- This pass filed none. It edited #5091, which gains a third sighting.

| milestone | open | closed | state |
|---|---:|---:|---|
| M1 — Spec infrastructure | 0 | 3 | done |
| M2 — Foundation leaves | 0 | 5 | done |
| M3 — Datatypes vertical slice | 1 | 14 | complete; #3477 (xs:duration's grammar) is `blocked` on the owner |
| **M4 — Schema parsing** | **63** | **184** | active, at its ruled floor |
| **M5 — Instance validation (XML)** | **9** | **139** | active, at its ruled floor; #5108 and #5096 (defects, banded) |
| **M6 — XPath required subset** | **6** | **46** | active |
| M7 — XPath 2.0 growth | 2 | 1 | #5082 (a false accept, banded) and #2619 open |
| **M8 — JSON instance adapter** | **3** | **58** | active; #5011 and #5042 `ready`, #2670 `blocked` |
| M9 — Codegen | 3 | 88 | **done**. Residue: #3286 (tooling), #3178 (low) and #2977 (`blocked`) |
| **M10 — Codec** | **55** | **304** | **north star**: fast-path slices, three of them `blocked` (#4987 on #4983, #5102 on #5083, #5105 on #5103 and #5104), with #5109, #5050 and #5032 (defects), #4789 (union enumeration pins), #4803 and #4945 (test tooling), #4830 (golden regeneration), #4942 (docs, banded), and #4753 (a refactor) |
| M11 — BER instance adapter | 0 | 0 | no issue; no instance-encoding ruling yet |
| **M12 — Native backend completion** | **5** | **16** | #5040 `ready`, the next ruling; #4793 and #4903 `ready`, both `backendtest` coverage; #4678 and #4686 each `blocked` on an agent ruling |

The open issues are **414 `ready`, 23 `blocked` and 2 `epic`**, which sums to 439. No issue is `needs-replan` or unlabelled. The open `kind/process` issues:
- #1885 (`blocked`).
- #4577 and #4649, banded (Tier C), each on a grounding.
- Thirty-two for the next `/retro`: #4498, #4515, #4516, #4524, #4531, #4537, #4559, #4560, #4585, #4624, #4639, #4676, #4680, #4684, #4706, #4733, #4754, #4764, #4771, #4775, #4787, #4825, #4846, #4849, #4860, #4873, #4967, #4968, #5012, #5045, #5057 and #5097. With them goes #3273, plus #4577 or #4649 where its grounding rules a document edit.

- **`blocked` is 23**, up two: #5102 and #5105 were filed `blocked`, and nothing was unblocked.
  - `go tool issuefeed -owner-comments` prints "no owner comment since the blocked label on any of the 23 open blocked issues".
  - `queueaudit` class 3 reads 0: no blocked issue's `## Depends on` is fully closed.
  - **#4678 still waits on a warden verdict** ruling its (A) versus (B), and **#4686 on a steward ruling** naming the codec-conversion edge. Neither issue has been updated since 2026-12-23.
  - #1609's arms read `schema` Fail 95 (arm 1 fires at 0) and Total 15398. No landing touched `xsd` or `xpath`, so neither its arm 3 nor #2533's trigger has fired.
  - #2977's consumer trigger has not fired, and #4112 still waits on #486 (open).
- **Measured refactors.** Every recorded command was re-run at `68e4f9cc`. **None grew:** #363 2, #1080 8, #1735 5, #1757 1, #1865 2, #1958 2, #2101 0/1, #2205 1, #2237 24, #2239 2, #2329 1, #2359 14, #2373 16, #2374 22, #2375 1/1, #2595's first figure 1, #2600 2, #2601 0, #2663 4, #2675 3/1, #2793 3, #3294 5, #3301 2, #3531 6, #3532 2, #3533 6, #3551 1, #3648 2, #3656 2, #3699 4, #3700 3, #3701 2, #3918 1, #4488 2 and #4589 58. #4753, #4474, #3392, #3307 and #3324 are unmeasured.

### Persona consultations

**Neither persona was owed this pass.** `go tool surface -base fd01ade1`, the tree of the 2026-12-31 libuser round, prints `surface: unchanged`. No file under `cmd/` changed, nor README.md, so the last cliuser round (#4540) stands. What moved is prose: `codec.Decode`'s doc and the package doc now state a bound of 10,000 nested elements (#5033), and `codegen`'s states what a union with a scoped member decides (#4973).

**Six libuser rounds stand unconsumed**, in #4852, #4820 and, four of them, #5004. No develop session has taken a persona issue. All are doc-only and stand in Tier B together, #5004 first.

M10 faces the API through `codec` and `codegen`'s fast file, and M12 through `builtin/native`, `builtin/strict`, `value` and `value/backendtest`. M9 faces the API through `codegen` and the CLI through `goxsd8 gen`. M4, M5, M6 and M8 face the API through `parser`, `loader`, `xsd`, `validate`, `value`, `xpath` and `validate/jsonsrc`, and the CLI through `goxsd8 parse` and `validate`.

### Working band

This is ordered for a `/develop` session: take the highest row you can start. **Run `wipsurvey` fed before starting**; its WORKING BAND section prints each row's state. Each row names one issue (#1636).

**Take a Tier B row when any Tier A issue is LIVE.** Every Tier A lift edits `codegen/fast.go`, often the same functions, and the sibling that lands second pays a merge and often a fresh judge round (#4577).

**Tier A: the north star.** The rows M10's exit asks for, ordered by what is nearest to landing, then by expected yield.

| # | issue | why here |
|---|---|---|
| 1 | #5053 | **{assertions} of `if`, and of `=` between two children.** 2. EXPIRED at the survey, implemented and green: its one reject is the `instance of` sentence of `codegen/doc.go`, for which the verdict gives the wording to check. Take it over, mend the sentence and send it to judgment. |
| 2 | #5070 | **A unique's xs:double, xs:float, date, time or duration member across targets.** 9. EXPIRED at the survey, its pre-flight approved and no code: take it over at the mason. |
| 3 | #5041 | **An attribute use in the XML Schema Instance namespace.** 9. LIVE at the survey, its pre-flight posted. |
| 4 | #4885 | **A list among a union's basic members.** 9. #4976 landed the comparison stE069, stE080 and stE081 need. |
| 5 | #5099 | **{assertions} that count or find descendants, or read a path below a child.** 9, the largest split of #5053 and not a cheap one: its Notes say why. |
| 6 | #5018 | **{assertions} over `$value` of simple content.** 4, and 8 more if its pre-flight takes the constant form its Notes name. |
| 7 | #4881 | **An identity constraint's field `@*`.** 7. |
| 8 | #5017 | **{assertions} comparing untyped attributes**, which can raise. 6. #5026 and #5048 landed the renderings it needs. |
| 9 | #4999 | **A repeated model group in a choice's alternative.** 6. |
| 10 | #5027 | **A wildcard that matches nothing costs its content no `Decode<N>`.** 5, and its lift is measured: +5. |
| 11 | #4940 | **A flattened group nested in a sequence.** 5. |
| 12 | #5100 | **{assertions} quantifying over siblings**, with a count under a value predicate and `=` over a list of constants. 4. |
| 13 | #5083 | **{assertions} calling `string-length` or `string` on a child.** 3, and it unblocks #5102, 2 more. |
| 14 | #5090 | **{assertions} calling `starts-with`, `contains` or `ends-with` over a string attribute.** 2, in a row of 20. Same files and the same empty-sequence rule as #5083: a session can take both. |
| 15 | #5101 | **{assertions} counting a union of attributes, or children by their attributes.** 2, in the row of 26. |
| 16 | #5032 | **A `Decode<N>` of a wide recursive type overflows the stack.** #5033 re-stated its bar: `errors.ErrUnsupported` past 10,000 levels. |
| 17 | #5050 | **`Generate` costs leaf matches times wildcards for each `Decode<N>`.** 5.8 s over 200 of each; what #5028 left. |

Every Tier A row, #4789, #4803, #4830, #4945 and #4971 share `codegen/fast.go`, `fast_test.go`, `codegen/doc.go`, `codegen/share.go` or `internal/fastdecline`. They merge by position. Whichever lands second regenerates the goldens by `go test ./codegen -run 'TestFastGolden|TestGenerateGolden' -update`. **Refill the seam by hand to the base width, never with `commentwrap -fix`** (#3214). The bodies of #4789, #4880, #4881, #4885, #4939, #4940, #4956, #4961, #4966, #4977, #4980, #4983 and #4995 are over 60,000 characters, near GitHub's size limit: note them by comment.

**Tier B: defects outside the fast path, the next ruling and the persona docs.**

| # | issue | why here |
|---|---|---|
| 18 | #5108 | **`validate` ends the process on a document nested past about 126,000 levels**, in XML and in JSON, and `goxsd8 validate` exits 2, the code its help gives usage faults. No caller can recover. M5. |
| 19 | #5096 | **A unique accepts a duplicate `0 NaN`, and a keyref to it is charged**: a false accept and a false reject of `validate`. M5. It edits `validate/cvcidentityconstraint.go` alone. |
| 20 | #5082 | **`fn:string` over a nilled child beside another holds where it raises err:XPTY0004**, a false accept of `validate`. M7. It edits `xpath` alone. |
| 21 | #5109 | **`codec.Append` ends the process on a deep value**, some within the depth `Decode` admits. M10, and its exit asks for it. It needs no edit of `codegen/fast.go`. |
| 22 | #5011 | **`jsonsrc.Validate` locates a reader's fault by the Go toolchain that built it.** M8, from #4872. |
| 23 | #5040 | **Rule native's next representation, or close M12 at int64.** A ruling and its slices, no code. M12 follows M10. |
| 24 | #4789 | **Pin a root union enumeration over float NaN/-0 and over an unzoned date** against `codec.Decode`, or fix the `Decode<N>` that disagrees. |
| 25 | #4843 | **A bound {value} tested against each base facet separately**, not against their joint value space. #4842 added a second accepted row to it. |
| 26 | #4848 | **A NaN bound on precisionDecimal, float or double is accepted.** The oracle rules against the float Note first. |
| 27 | #4785 | **`CheckDerivation` accepts an explicitTimezone or whiteSpace facet outside its three-token domain.** It cross-references #1851. |
| 28 | #4827 | **A bound {value} against base patterns over float, double, duration, date/time and precisionDecimal.** It owns #4783's narrowed marker. |
| 29 | #4828 | **The over-budget arm of #4783's product search**: decide it, or measure that no schema reaches the cap. |
| 30 | #5004 | **`xpath`'s condition readers' docs, from four libuser rounds, 2026-12-28 to 2026-12-31.** Two readers in a row met its row 9. Same files as #4983, #4984 and #4986. |
| 31 | #4852 | **`value.LeastScaled`'s and `value.MemberContext`'s docs, from the 2026-12-21 libuser round**, with one row of the 2026-12-28 round's. Same files as #4820 and #2954; a session can take both. |
| 32 | #4820 | **`value.ScopedEmitter`'s docs, from the libuser round before it.** |
| 33 | #5042 | **README's package table and `jsonsrc`'s opening say late that the JSON must follow the mapping.** M8, same package doc as #5011. |
| 34 | #4942 | **`Generate`'s doc puts five paragraphs on shared documents ahead of its errors**, and six false doc sentences. It edits `codegen/doc.go`, so a slice there absorbs it. |
| 35 | #4971 | **`Append<N>` for an element with a constraint over an integer or a defaulted bool.** Its edits are run; no census reads it. |
| 36 | #4793 | **`value/backendtest` drives no `EmitScoped`.** M12. |
| 37 | #4903 | **`backendtest.Run` certifies nothing of xs:precisionDecimal.** M12. Same package as #4793. |
| 38 | #4770 | **`checkCapabilities`' doc quotes the capability rule from the wrong doc.** Same package as #2954. |

**Tier C: process and tooling that cost rounds, then the last stamp's order.**

| # | issue | why here |
|---|---|---|
| 39 | #4577 | **A same-file landing under a live claim costs a mason or a judge round**: over thirty sightings, one of which ended in #4911's park. Its grounding rules among five arms. An arm that is a document edit is the `/retro`'s to make. |
| 40 | #4874 | **The gate fails under go1.27**: `go tool lint` at typecheck and one `issuefeed` test. The container's default is go1.27.5, and sessions pin a go1.26 toolchain by hand. |
| 41 | #4830 | **A `go:generate` directive that rewrites the codegen goldens.** Every Tier A landing regenerates them. |
| 42 | #4803 | **A test holds `fastdecline`'s Condition contract over `fast.go`.** Six of the 198 Conditions have had two sites since #4957, so the contract is broken on `main`. |
| 43 | #4945 | **`declinesSchema`'s counter names collide across branches without a conflict.** Six merges. Take it while no fast-path slice is under judgment. |
| 44 | #4649 | **A false clause the mason writes into a comment reaches the judge.** Its grounding picks a tool, a hand-off block or a pre-judge read. A hand-off block alone is the `/retro`'s to make. |
| 45 | #3214 | **`commentwrap -fix` refills a whole paragraph at the edited line's width.** Twenty-two sightings. Same tool as #4073. |
| 46 | #4073 | **`commentwrap -fix` fills at the pre-reflow width.** Same tool as #3214. |
| 47 | #4570 | **A command writes the mason brief's gate line.** |
| 48 | #4589 | **parser/xmltree's well-formedness messages drop `§`** (58). Same files as #2953. |
| 49 | #5091 | **A fed `gapaudit` run takes 4 min 24 s**, past the 2-minute default of a foreground command. Three `/backlog` passes in a row. Same tool as #4821. |
| 50 | #4821 | **`gapaudit` drops a citation on the line that opens the next marker.** Four false Group 1 rows and two false Group 2 rows. Same tool as #1735 and #5091. |
| 51 | #1735 | **gapaudit and wipsurvey migrate onto `tools/internal/issuefeed`** (5 functions over 3 files). |
| 52 | #4561 | **queueaudit's class 7 over-report, struck-trigger row and three known limits.** |
| 53 | #4089 | **`restatements` separates owner-level flags.** Same tool as #4027. |
| 54 | #4021 | **A probe's `go build` of `cmd/goxsd8` leaves a binary `git add -A` commits.** |
| 55 | #4155 | **`wipsurvey` prints a landed pass and a live claim as `STRANDED PASS`**. Same function as #1897. |
| 56 | #3533 | **One home for the anonymous-type label** (6). |
| 57 | #4027 | **`restatements` reads a `.md`-only diff as clean.** Same tool as #4089. |
| 58 | #3398 | **A landed `docs/LOG` entry left as a removal and parked.** |
| 59 | #2539 | **`surface` counts an unexported receiver's method.** Same tool as #2203. |
| 60 | #3880 | **`backendtestgen` derives no `xs:string` Invalid vectors from Char's complement.** |
| 61 | #4488 | **`TargetError` marks a `Package` refusal, so `gen` stops re-running `CheckTargets`** (2). |
| 62 | #3700 | **An opaque `validate.Inherited`** (3). It needs its own grounding first. |
| 63 | #3701 | **One shared attribute adapter** (2). Same file as #3700. |
| 64 | #3699 | **`SchemaView`'s four methods with no consumer through the view** (4). |
| 65 | #3656 | **One key-dflt-att clause 4 predicate** (2). |
| 66 | #3648 | **One exported xsderr constructor for a delegating charge** (2). |
| 67 | #3551 | **One exported `<group ref>` resolver** (1). |
| 68 | #3918 | **`normalizedLexical`'s replace branch calls `value.ApplyWhiteSpace`** (1). |
| 69 | #3532 | **`LookupNamespace` renamed `LookupPrefix`** (2, six implementers). |
| 70 | #3446 | **A phrase census that sees a phrase wrapped across comment lines.** |
| 71 | #3393 | **`rulecat` emits no dotted rule IDs.** |
| 72 | #3363 | **Pin doc.go's `"12,50"` exemplar.** |
| 73 | #3531 | **`UnfollowedDirective` carries its kind, schemaLocation and namespace** (6). |
| 74 | #3286 | **`gencensus` type-checks what it counts.** It is M9's measure. |
| 75 | #2203 | **`surface` is blind to signature changes.** Same tool as #2539. |
| 76 | #3324 | **Pin the text of `validate`'s remaining unpinned messages.** |
| 77 | #3204 | **A § number cited beside an anchor ID, or bare, is unchecked.** |
| 78 | #3294 | **Retire `xsd`'s planned Walker** (5). |
| 79 | #2748 | **`issuefeed -comments`.** |
| 80 | #3301 | **The third whitespace copy moves onto `value.ApplyWhiteSpace`** (2). It goes with #3918. |
| 81 | #4380 | **A STYLE ID's gloss in a draft issue body is checked by no tool.** |

**Named below the band, on purpose.**
- **M10, residue under its exit sentence**, taken where a slice in the same functions absorbs it:
  - Bound 4 or more: #4980 (rows of 4 and 2, so M10's exit does not ask for it), #4995, #4983, and #4984 (two rows of 2). Bound 3: #4939.
  - Bound 2 or less: #4977, #4966, #5056, #5061, #5080 and #5103 (2 each), #4985, #4990, #4956, #4961, #4880, #5008, #5076 and #5104 (1 each), and #4986, #4759, #4761, #5014, #5036, #5064, #5084 and #5095 (0).
  - `blocked`: #4987 on #4983, and #5105 on #5103 and #5104.
  - No issue owns eight cases in four rows: an abstract complex type (3), which `admissible` declines by design; a member union with a facet of its own (3); and two single cases, s3_4_1v02 and vc014, dismissed in post-land entries.
  - #4753 (`bindingsOf`'s toolchain-dependent allocation) is unmeasured until its alloc row exists; #4754's ruling decides which toolchain measures it.
  - The xsi:type decode row (122) and the by-design encode rows are rulings, not unfiled work.
- **M12:** #4678 and #4686 are `blocked` on a warden verdict and a steward ruling. Next action 4 asks for both.
- **For the next `/retro`, not a develop session:** the thirty-two under **Milestones and queue**, and #3273. Each one's whole deliverable is a process-document edit (cartographer.md step 4). #4754's arm (A) also edits `go.mod`, and the retro names who lands it. #4846's and #4967's remedies may be tools, and each earns a row once one is chosen.
- **`loader` and `internal/schemaloc`:** #4474 (unmeasured), #466 and #845.
- **`cmd/goxsd8`:** #4384 (a ruling on schema-side paths; raised three times by cliuser), and the `usage` editors #1432, #1549 and #1185.
- **M4:**
  - #4198 (cos-nonambig's reached-subset ceilings; no lane bound).
  - #3306 (an oracle question first).
  - #3307.
  - #1851 owns the rule for an out-of-space count literal; the four `GAP(xsd)` markers #4616 added name it, and #4566's `NewFacet` panic is its precedent. It cross-references #4785.
- **M9 residue:** #3178 (low). #2977 waits on a consumer; #4488 is not one.
- **M8:** #2670 (it waits on #1601's ruling reopening).
- **`xsderr`/`validate`:** #4112 (an instance path on a violation) is `blocked` on #486 and a carrier ruling.
- **`xsd`, gap-accepted fixtures:**
  - #2087 owns au-props-correct clause 3's undecided acceptance (#4136's markers), and #4512 added arm (1').
  - #667's landing decides #4136's R3(d) fixtures (its Notes).
  - #1462 owns no-xsi on the component footing.
  - #607 (`NamespaceConstraint`'s type doc and `DisallowedNames`' spec cross-reference) goes with #606, same file.
- **T5a sweeps:**
  - #2948, #2949, #2950, #2953, #2954 and #2955.
  - #2953 owes `parser/xmltree/doc.go`'s dependency list, which #4486 lengthened.
  - #2954 shares files with #4852 and #4820, and holds the 2026-12-21 libuser round's finding 8.
  - #2955 is same-package with #4474.
  - #2985 goes with #2955 or alone, and #1408's README tokens go with it.
- **Library contract:** #1382, #1371, #1454, #1594, #1685, #1088, #1005, #1430, #1094 and #486.
- **Locators and messages:**
  - #1453 and #1851, which #3648's Notes order.
  - #1801 is rebased onto #3463's `bindQName`.
  - #476's bracket ruling decides what CLI users see.
- **M5, `conformance/subtreeroot.go`:** #2237 (24) and #755.
- **Persona documentation, re-sighted:**
  - `validate`: #1595 and #1408.
  - `cmd/goxsd8`: #2419, #1434 and #398.
  - `value`: #557 and #1142.
- **M7:** #2619 (a warden ruling on its `xpath` export first).
- **`xpath/cta.go` and `xpath/ctaparser.go`:** #2595, #2675, #2416 and #2533.
- **M6:**
  - #2663 (4) and #2662 share `validate/cvcassertion.go`.
  - #2455, #2437 and #2394 are in `xpath/assertion.go`. Take them one at a time, with #889.
- **STYLE E5 and E4 sweeps:** #2373 (16), #2374 (22), #2375 (1) and #3392 (unmeasured). #4589, banded, is the `parser/xmltree` sweep of the same rule.
- **M5 residue:** #2494, #1825, #1250 and #920.
- **M4, where `Ratchet: unchanged` is expected or the bound is small:**
  - #2087, #2052, #1873, #1877, #1883, #1887, #1801 and #1777.
  - #1998 and #1953 are in `xsd/contentrestricts.go`, so either one fires #1609's arm 3.
- **Docs and bookkeeping:** #2679, #2624 with #793, #1803, #1881, #785, #1343, #1502 and #656.
- **`value`:** #721, #2045, #462, #546, #552, #787, #1496 and #2205 (1, flat).
- **`regex`:** #2148 and #2147.
- **Tooling, after the band:** #1897 (same function as #4155), #2542, #2605, #2541, #1935, #2070, #2066, #678, #1464, #1838, #1794 and #839.
- **Refactors:**
  - #2601 (0), #2600 (2), #2793 (3), #2239 (2), #2359 (14), #2329 (1), #2101 (0/1), #1958 (2), #1865 (2), #1757 (1), #1080 (8) and #363 (2), and the E5 list above.
  - Unmeasured: #3034, #989, #1736, #1701, #845, #1825, #2416, #2419, #2437 and #3307.

### Next planning action

1. **The `/retro` is overdue by three cycles: it was due 2026-12-13, 2026-12-20 and 2026-12-27, and none has run since 2026-12-06.** The next is due 2027-01-03. Run it before the next `/backlog`; this is the fourth pass in a row that asks. It discharges the thirty-two process issues listed under **Milestones and queue** and #3273. Take five first:
   - #4733: part 1 as CLAUDE.md spells it does not reliably pass here or on CI. It is at 92 sightings, and `codec` alone took 538 s of the 600 s default uncached. Its arm (A) edits CLAUDE.md's gate block and `gate.yml`.
   - #4577: rule its arms, or send it to a grounding. It costs the most rounds: #4976's landing voided #4973's accept and cost a merge round and two judge rounds.
   - #5097: sessions end between delegations with no RESUME, and a landing's post-land pass is then skipped or stranded.
   - #4764: the same-file re-notes each landing adds to over forty bodies have taken thirteen open ones past 60,000 characters, of GitHub's 65,536, which cartographer.md's "Issue bodies" rules against.
   - #4967 and #4968: a merge of `codegen/doc.go` leaves damaged prose no gate part reads, and a merge round decides what it could have declined. Each has cost a judge round or a landing.

   It reads the product share of the last windows: 7 of 11 sessions, 9 of 11, 7 of 9, 1 of 1, 9 of 9, 11 of 11, 9 of 9, 10 of 11, 9 of 11, 9 of 11, 8 of 8, 10 of 10, 10 of 10, 17 of 17, 9 of 9, 8 of 8, 7 of 7, then 4 of 4.
2. **Take over #5053**, row 1, one sentence from an accept, then #5070. While either or #5041 is LIVE, take #5108, #5096, #5082 or #5109, which edit `validate`, `xpath` and `codec` and not `codegen`. Take a pre-flight's yield by a throwaway lift with `fastcensus` over it: a first-decline row does not see the next decline (#4869).
3. **Ground #5040, M12's next ruling,** before M10's last rows land, so that the milestone after M10 has a startable slice or an exit.
4. **Request the warden's (A)-versus-(B) verdict on #4678 and the steward's codec-conversion ruling on #4686.** Each is one agent round on its thread, and each verdict fires its issue's trigger. Both have been owed for twelve stamps.
5. **Owed to a human:** #1885, #2081, #1790, #2022, #2749, #3031 and #3791, the ref deletions listed above, and PRs #3337 and #2735.

## Milestones

### M0 — Scaffold — done

Repo layout, docs, local specs plus conversion tooling, W3C suite
submodule, per-package `doc.go` contracts, agent personas and commands,
lint gate.

### M1 — Spec infrastructure — done

The hfn → TypeSpec generator emitting `builtin/gen_typespec.go` for all 49
builtins including precisionDecimal, sourced from Appendix E and the
per-type property tables; the conformance ratchet (expectations
load/compare/merge, upward-only, `suite.xml` runner, lane files); and
`xsderr`'s `Rule`/catalog wiring.

### M2 — Foundation leaves — done

`xsderr` (Error/Rule/Loc plus narrowing helpers), `loader` (Resolver with
Dir/FS/HTTP/Map/Chain), `parser/xmltree` (streaming position-tracking
decoder), and the `xsd.QName` expanded-name type that `value.Backend` and
the builtin table key on. Full unit tests; fuzz targets for xmltree.

### M3 — Datatypes vertical slice — complete

All 20 primitives mapped; the facet pipeline, value spaces and canonical
mappings behind the **`datatypes` lane**. Remaining open work is
follow-up, not milestone scope.

### M4 — Schema parsing — active — [epic #79](https://github.com/kud360/goxsd8/issues/79)

Three-phase parser over the composition model — include, import, redefine,
override, chameleon coercion — with UPA, EDC and particle restriction
designed into the model shape from the start, plus the `xsd` component
model and the finalize/resolve phase (`src-resolve`, dependency-ordered
finalization, named-circularity rejection). **`schema` lane.**

The original carve (#167–#183) is landed. **Every §3.4.2 complex-type
representation form is now produced**: `<simpleContent>` with
`<restriction>` was the last one declined outright and #909 built it on
2026-08-22. Open work is the long tail of producer widening, finalize
validity and composition edge cases, and it has changed shape — what
remains is predominantly **s4s grammar faults the producer decides and
ACCEPTS** rather than forms it cannot build. The two exemplars this
paragraph used to name, #956 (child order and `maxOccurs` across the
derivation alternants) and #958 (a facet element name the gate admits and
the producer drops), both landed on 2026-08-22/23; **#884** (malformed named
`<group>` bodies collapsing into one `mgd-props-correct` message) joined them at
`b3f295a`, and **#972** — an XSD-namespace child §4.1.2's
`<simpleType><restriction>` has no position for, dropped by `restrictionFacets`
so the producer built a schema the harness called `valid` — landed at `e491ddb`
for **`schema` +26** — the family's largest single move until **#1047** took
`schema` +34 on 2026-08-28. **#471** landed the local `<element ref=>` carrying
`substitutionGroup=` on 2026-09-03 (`31263ed`, `Ratchet: unchanged` — the
grammar-level `use="prohibited"` shape rejects with no case in the corpus to
bank) and its grounding carved two siblings from its scope: **#1205**
(`final=`/`abstract=`, the other grammar-prohibited pair) and **#1206**, which
**landed 2026-09-04** (`1780670`, `schema` **+16**) — `src-element` clause 2.2's
prose-only eight attributes on a local `<element ref=>`. **#1205 LANDED
2026-09-06** (`24ac7d3`) for `schema` **+5**, and it retired this family's
"ratchet-neutral by construction" inheritance: #471's neutrality came from
reaching the `ref=` form ALONE, while #1205 also reaches the inline form, where
six local fixtures exist and five moved. Its `ref=` arm IS neutral as predicted
(**0** fixtures suite-wide pair `ref=` with either attribute), and the inherited
prediction never shipped as a claim because that issue's own Acceptance made
measurement a precondition. **#1206's own landing then
carved two more**, from a UTF-16LE corner of the suite no UTF-8 grep had
reached: **#1215** (`src-element` clause 4, `ed-with-ns`) and **#1216**
(`src-attribute` clause 6, `att-with-ns`). **Both LANDED 2026-09-04** —
`976bdc2` for `schema` **+4** and `aeaf59e` for **+5**, each banking one and two
cases past its own prediction — and **each carved a successor from its own
boundary**: #1216's two `GAP(xsd)` markers became **#1242** (clause 6.1's one
reachable failure, a local `<attribute ref=>`) and **#1243** (an
`<attribute use="prohibited">` escaping clause 6 entirely), and **both have now
LANDED** — #1243 on 2026-09-05 (`3febb22`) and #1242 on 2026-09-06 (`6e95f25`),
**each `Ratchet: unchanged` and each measured that way by `go tool suiteindex`
construct census rather than assumed** — ratchet-neutral like #471 before them
(NOT like #1205, which banked **+5** on its inline arm), but the first two of
the family to prove it with an instrument instead of a grep. **#1243 carved one successor, #1242 carved none**,
which ENDS the run below: #1270 (`src-attribute` clause 4 charged nowhere on the
`use="prohibited"` branch) was #1243's, and #1242's landing closed its arm with
no residue. **#1270 has itself now LANDED — 2026-09-06, `d0fd4c6`,
`Ratchet: unchanged` and measured that way by construct census — and it carved
NO successor of this family either.** Its two residues are #1301 (a duplicate
clause-4 predicate surviving at the top-level producer, still open) and #1300 (a
process defect about how a gate command is invoked — **LANDED 2026-09-07,
`34aee07`**, `Ratchet: unchanged`); neither is a producer that decides and
ACCEPTS, so neither extends this family. **#455 has now LANDED too — 2026-09-07,
`8aca2a3`, `Ratchet: unchanged`, structurally excluded before it was measured
twice — and it CARVED a successor: #1328** (`use`, `form` and the two
`*FormDefault` attributes compared raw at every site, measured accepting
`use="foo"` and reading `use=" required "` as `{required}`=false). It also
unblocked **#456**, which was filed long before and is a discharge rather than a
carve. **#931 has now LANDED too — 2026-09-08, `c5e5e375`, `schema` +6
(fail → pass), zero regressions** — the occurrence attributes on a named
`<group>`'s body compositor, and this chain's first non-zero since #1205's +5.
**It ends the zero run**: the four landings before it all read
`Ratchet: unchanged` (#1243, #1242, #1270, #455) and the fifth banked six, so
ratchet-neutrality is a property of the individual member and not of the family,
and no further member may inherit the prediction. **It is also the one member
whose count was NOT taken by construct census** — its prediction came from a
hand-written producer-level probe, was wrong on three of its four named
candidates and under-predicted the lane by two, which is the defect **#1332**
owns. It carved no producer-side successor: #1332 is `kind/process` and **#1333**
pins the `xs:redefine` entry into `buildDefinitionModelGroup` by test, and
neither decides and ACCEPTS. **#456 has now LANDED too — 2026-09-08,
`5b84206`, `schema` +20 (fail → pass), zero regressions** — every one of the
twenty a suite-declared-`invalid` fixture writing an xs:boolean schema
attribute outside `booleanRep`. **It is the SECOND consecutive non-zero and the
largest single bank in this chain's record** (against `unchanged`, #1205's +5
and #931's +6), which settles what #931 opened: the run of four ratchet-neutral
landings before it was the anomaly, not the rule, and no member may inherit
either prediction. **It also answers #931's census defect from the other
side.** `go tool suiteindex` could not take this census either — it censuses by
construct, and this population is defined by attribute VALUE — but the member
said so before being asked and predicted the twenty EXACTLY by censusing the
attribute values directly. **Naming the instrument's limit is what #931 did not
do**, which is the distinction #1332 now owns. It carved no successor: its one
unmet acceptance item was dispositioned to the existing #717, not filed.
**#1328 has now LANDED too — 2026-09-09, `51d9cf9`, `schema` +18 (13968 →
13986, fail → pass), zero regressions** — `use=`, `form=` and the two
`*FormDefault` attributes read as ·actual values· rather than raw literals, all
four being `xs:NMTOKEN` restrictions Appendix A enumerates and `cvc-datatype-valid`
stating no fallback clause. **It is the THIRD consecutive non-zero** (#931 +6,
#456 +20, now +18) and **the first member of this family to predict its flip set
EXACTLY**: banded on 24 enumerated fixtures plus ten measured shapes, it banked
the body's 18 `fail` rows to the letter and left the 6 `pass` rows the body
flagged as the risk unmoved — the census re-taken against the tree rather than
trusted from the body. **It carved NO producer-side successor.**
`effectiveDerivationSet`'s silent drop of unrecognized
`block`/`final`/`blockDefault`/`finalDefault` tokens is ruled out of scope AND
unfiled by its own Notes, on a different spec reading (`blockDefault` *"may
include values other than"* the relevant set); its arbiter's one non-blocking
observation was ruled not a STYLE T4 defect and recorded rather than filed; and
#653, whose items 3 and 4 this landing discharged, took a thread comment and a
body re-statement rather than a new issue. Live producer-decides-and-accepts
members are now **#929** alone — which #455's landing widened to own
`minOccursZero`'s clause-2.1.3 compare as well as `maxOccursZero`'s. **The family
carved a successor at
every landing from #471 through #1243, and #1242 is the first that did not** —
one reading is the tail reaching zero, the other is that this pair was narrower
than its predecessors; two more landings decide it. **#1270 was the first of
those two and came back empty; #455 is the SECOND and came back with #1328**, so
the test the last stamp set is answered — but **#1328 is itself the THIRD
CONSECUTIVE member to carve nothing**, after #931 and #456, so *"the family is
still carving"* is no longer the reading the record supports: the generator is
producing landings and lane movement, not successors, and the queue this family
feeds has narrowed to #929 alone. Note what carried the one carve there was —
#455's successor came out of an ARBITER's non-blocking scope note, not out of a
construct census, which is a different generator from the one #1270 and #1242
exhausted; #1328's arbiter produced a non-blocking observation too, and that one
was ruled not a defect, so the generator fired and came back empty. A
second, narrower family opened beside it — the rejections the
producer already makes **correctly but describes badly**, whose bar
`xsderr/doc.go` set with #966 — and it is **discharged**: #975 landed at
`1dcffbf`, so every s4s-grammar rejection now names its Appendix A production.

**A THIRD family is the one that has been paying, and it has SIX landed
members.** #1030's unmapped-construct census turned the "decides and ACCEPTS"
family from a shape into a list, and the list delivered `schema` **+34**
(#1047), **+23** (#1046, plus `instance` +15), **+21** (#1076), **+16** (#1048)
and **+2** (#1099). For #1046/#1047/#1048 the gate-side alternative was
**measured and ruled out** — widening `conformance/schema.go`'s shape gate costs
a banked ratchet win — and #1076 and #1099 arrived with no measured count at
all, banded on the criterion *"the shape is in the suite's invalid corpus"*
instead. **That criterion is five-for-five on DIRECTION and predicts nothing
about MAGNITUDE**; the +21 and the +2 came from the same family four days
apart. The Status section carries the consequence for how the band is ordered.

**The sixth member is #1275 (`34c39be`, 2026-09-07) and it is the first to bank
NOTHING — because it did not use the criterion, it measured.** A twelfth
`s4sModel` orders an `<alternative>`'s own children against `xs:altType`, the
same section 5.1 first-bullet fault #1047 and #1076 charge at their positions;
the corpus was censused before implementation and holds **no** `<alternative>`
carrying an out-of-model child across 232 occurrences in 81 fixtures, so
`Ratchet: unchanged` was predicted and then measured. **The criterion is a proxy
for a census that `go tool suiteindex` can now take directly**, and where the
two disagree the census is the fact — that is the methodological change this
member carries, not a sixth data point for the proxy. Read the criterion's
five-for-five as five-for-five *among issues banded on it*, which is a smaller
claim than it looks.

**The family replenishes itself as it is worked, which is what to expect and
not tail growth** — every issue it has added was filed by the post-land pass of
a landing that moved the lane. **Its shape is also changing**: #1047, #1076 and
#1099 all widened `checkS4SChildOrder` or its callers, and the issues arriving
now — #1097 (`32070b8`) and **#1136** (`d854e1d`, 2026-09-05), both landed, and
open #1098, #1133 and #1135 — are defects *in* that widening rather than further
sites for it. **A producer that decides more is a producer with more to get
wrong, and the census does not name that class.** #1136 is the one that stopped
the accumulation: it replaced four independent local run-order guesses with ONE
recorded decision, and its own follow-ups (#1246, landed 2026-09-07 as
`a363592`, and #1247, landed 2026-09-08 as `77b0419`) are about that record
rather than about a fifth guess. **That record now states a rule scoped by
WHERE rather than a family roster**, and #1247's own follow-ups (#1342, #1343)
are about its wording rather than its membership.

**#1275 shows the site-widening half is NOT exhausted, and it arrived from a
third route again.** It is a further SITE — a twelfth `s4sModel` at a position
nothing had ordered — not a defect in the widening, and it came from neither
#1030's census list nor a run-order defect: #1050's reconciliation of
`parser/census.go`'s Scope prose NAMED the silence in the tree and tracked it
with nothing, and #1275 was the filing that was owed. **Every widening site the
producer still owes is discoverable from that Scope section**, whose remaining
live silences it enumerates; the open **#1276** would make that section's truth a
DERIVED test rather than prose, which is what would turn the remainder into a
list the way #1030 did once already.

**Two more of this family landed 2026-09-09/10, and between them they closed
the two AXES rather than two more sites.** **#1369** rejects an unprefixed
attribute no Appendix A production of its element declares (`schema` **+17**),
on a hand-transcribed roster of all 49 productions; **#1380** rejects an
XSD-namespace `<schema>` child Appendix A admits at no top-level position
(**+9**), and its load-bearing finding was that **the parser charge alone banks
ZERO** — all twelve suite witnesses were declined by `conformance/schema.go`'s
top-level `default` arm, so the harness widening had to be absorbed. **What
remains after them is neither axis but the VALUES on them**: `maxOccurs="00"`
(#929), `##defined` (#606) and the eleven cases #731 carved into #1411–#1414 are
all attribute-VALUE faults. **#1391 landed the attribute axis they needed**, so
`go tool suiteindex '*@maxOccurs'` and its siblings now census them; #929 and
#606 both still predict `unchanged` for want of a census that is no longer
missing, and re-ranking them on one is owed.

**A schema-construction slice can sit OUTSIDE §5.1's grammar-and-`src-*` frame
entirely, and the expensive case is §5.3.** **That question is now RULED**:
§5.3 governs a failed `·resolution·`, so `Finalize`'s hard-fail is a deliberate
implementation policy choice rather than a spec requirement, and reversing it
costs 35 measured `schema` cases with no ratchet mechanism able to record the
loss — a call CLAUDE.md reserves to a human-filed issue. The ruling is on #1426's
thread; #1426 is closed `not_planned` and **#1498** carries the marker prose that
records it. **#1429** owns the harness guard the attempt broke. **Both missing
built-in component sets have LANDED** — **#1427** on 2026-09-12 (`c1f31b5`,
`schema` +7, `instance` +15) and **#1428** on 2026-09-12 (`cd36ad8`, `schema`
+2). **Neither waited on the ruling, and that is the finding** — the withheld
flips were a missing component set, not a §5.3 deferral, which is now measured
rather than argued.

**Read the milestone count as a floor.** The GitHub milestone holds the feature
slices; the comment-accuracy, doc and process issues that post-land passes file
against the same packages sit outside it — #1135 is M4 work carrying no
milestone today, and #1136 was too until it landed. **The sharpest instance for
LANE MOVEMENT is #1126**, which moved `schema` +475 and `instance` +113 in one
landing and carried no milestone, so the count did not move at all. (**#1411
passed it on the `schema` side on 2026-09-13 with +609**, banking the
`MS-Regex2006-07-15` corpus whole; #1126 remains the largest that moved two lanes
at once.) **The sharpest for SCOPE is #434**: a core §5.3
schema-construction issue, banded as the best lane slice in the queue, carried no
milestone for its whole life and closed outside M4's count.

### M5 — Instance validation (XML) — [epic #250](https://github.com/kud360/goxsd8/issues/250)

`validate` engine plus `validate/xmlsrc`: non-backtracking content matching,
identity constraints, `xsi:type`/`xsi:nil`, wildcards, open content, default
and fixed values. **`instance` lane.** *"Greedy"* is struck here and from
PRINCIPLES 14: #782 replaced the greedy walk with a live SET of partitions,
which `cvc-accept` clause 3.1's existential requires, and the invariant that
survives is no-backtracking rather than greed. **"Bounded" is struck too, and
by #1557 rather than by #782**: arm (b) made `partitionsBounded` an ESTIMATE of
the cover instead of an upper bound on live entries, and what survives
unconditionally is a per-item BUDGET — one item's cost is a constant of the
SCHEMA, never a function of the items already taken.

Carved 2026-08-12 into ten slices, #710–#719, and now **eighteen** — #766 was
split out of #714 by a warden pre-flight, #773, #774 and #775 out of #766 by
another, #782 and #783 out of #715 by its own, **#790** filed from #715's
warden verdict, which had named the seam and been read by nobody who filed it,
and **#1516** for the `{open content}` clauses. **All eighteen have landed.**
The last two, #773 (`c1851ae`, `instance` +9) and #774 (`5fb2cd5`, `Ratchet:
unchanged`), landed on 2026-09-24. #1516, #782 and #783 all landed 2026-09-16/17
and took `instance` 11151 → 11203. Of the thirteen that had
landed before this window, **#719** joined them on 2026-08-27 at `bd887cd`, wiring
`cvc-assertion` fail-open at every variety level and shipping the
`validate.Unevaluated` channel; it moved no lane and correctly so, because a
fail-open declines exactly where the engine already declined. It unblocked #56
and its successor **#1042** (assertion EVALUATION) is the first issue this
project has ever placed on **M6**. The other twelve: the infoset
seam and engine skeleton (**#710**), the `xmlsrc` adapter (**#711**) and root
dispatch (**#712**), none of which moved the lane and correctly so — the first
two decide no `cvc-` rule and nothing yet ran the cases; **the lane driver
(#713), which took `instance` off zero — 0 → 18 pass** (the #175 analogue, placed
fourth so every slice after it reports a real number); `cvc-complex-type`
clauses 2–3 (**#714**, 19 → 29); the `value.Backend` seam with the four
datatype-valid attribute charges (**#766**, 29 → 193); the greedy
non-backtracking content matcher (**#715**, 193 → 520); `cvc-complex-type`
clause 1.2's ·initial value· against String Valid (**#775**, 532 → 535), which
also closed #759 and landed `docs/STYLE.md` **E4**; **the descent (#790,
535 → 1017)**, which threads each descendant's ·context-determined declaration·
into the recursive walk (key-sva (§3.3.4.6) clause 3.1) — the largest single
move any lane has recorded; identity constraints and the ID/IDREF table (**#718**,
1017 → 1133); `xsi:type` and `xsi:nil` deciding rather than declining (**#716**,
+183); and a union-governed item classified by its ·validating type· (**#813**,
+9, unioned onto #716's). #913's cvc-type clause 3.1 landing added **9409**,
itself M5. **#1738** (`f6ab5b1`, 2026-09-27) added **10,508**, the largest single
lane move this project has recorded: the lane's first `valid` observation, for a
simple leaf root. Its second slice, **#1808** (`cb0f6e3`, 2026-09-28, +34),
admitted the complex empty leaf root. The third, **#1841** (`aad7b2c`, 2026-09-29,
+2204), admitted an assessed subtree root WITH content. Its successors lift that
gate's exclusions one decision at a time: the ID family (#1857), the content-less
root (#1855, which folded both leaf gates into `assessedSubtreeRoot`), identity
constraints (#1858) and xsi:type (#1859) have landed. Read the rest off the
queue by `conformance/subtreeroot.go`.

**Landings OUTSIDE this milestone keep moving this lane, by four distinct
mechanisms, and a running total of them is not maintained here** — take the
figure from the Status section's table (#646). The four:

- **A slice PRODUCES a component the engine could not previously see** — #733
  (a top-level `<xs:attribute>`'s inline `<xs:simpleType>`), #909
  (`<simpleContent>` `<restriction>`), the CTA pair #842/#851. **#1427 LANDED as
  the next of these on 2026-09-12** (`c1f31b5`) and is the mechanism's cleanest
  instance: §3.2.7's four built-in `xsi:` attribute declarations were seeded as
  COMPONENTS, a schema referencing one stopped hard-failing `src-resolve`, and
  **`instance` banked +15** alongside `schema` +7. **The figure this paragraph
  used to carry — 14 — was an inference transcribed from `wip/issue-434` and was
  WITHDRAWN at grounding** before the landing measured 15; read it as the worked
  example of why a transcribed prediction is re-derived rather than inherited
  (#1332).
- **A slice DECIDES a `{type table}` the engine previously withheld.**
- **The MEASUREMENT is fixed and the engine never changed** — #862, where
  `resolveExpected` was picking the wrong feature-scoped expected verdict, so
  the answers had been right all along. A lane can move because the measurement
  was wrong.
- **The SCHEMA the engine was handed is fixed** — #1001, where §4.2.2's
  ·conditional inclusion· removed declarations colliding under
  `sch-props-correct` clause 2, so five documents the engine had never been
  given a usable schema for became decidable.

**The largest of them is #853 (+141 at `2310710`) and it carries no milestone**,
which is a finding about the LABEL and not about M5's carve: it decides a `cvc-`
rule at assessment time on an XML instance, which is M5's own definition of its
scope, and it sat outside only because a `kind/gap` filed by a post-land pass
never acquired one. **Read the M5 milestone count as a floor and never as the
lane's remaining work** — the same caveat M4's section makes, for the same
mechanical reason, and the `instance` lane is where it costs most.

**#853 repeats #913's lesson rather than #790's.** It was banded UNMEASURED,
with an instruction to go count first, and outperformed every candidate that
arrived with a count: a slice that decides a *new* rule on a commonly-declined
shape moves the number far more than its rule count suggests. **The Status
section carries what three stamps of this have settled** — a document count is
a filter on candidates, never a sort key, and the invalid-corpus criterion
predicts direction and not magnitude.

**A flat M5 landing is routinely CORRECT and the section should not read as if
it were not.** #1043 (`5d3d222`) declined the ·governing type definition· of a
skip-wildcard attribute, withdrawing a `cvc-id` charge §3.10.4.1's Note says was
never owed; #1116 (`9919faf`) charged cvc-complex-type clause 2 against an
anonymous governing type behind a harness gate that admits no case of the shape.
Withdrawing a wrong charge on a document already banked `fail`, or deciding a
shape the executor withholds, cannot register as movement. **That is what the
ratchet's zero-flip-down means, and it is a result to explain rather than a
null one** — and #1116's explanation was banked and then paid out. **#1126
(`d433f7f`) deleted the harness gate #1116's `Ratchet:` trailer named**, and both
lanes moved on the same run: `schema` +475, `instance` +113. The charge was
right when it measured flat; the executor was what withheld it.

**The milestone's shape changed with #790, not just its number.** The first eight
slices decided the ·validation root· and nothing else, so each one bought tens of
cases; #790 bought 482 by making the same rules reach the other 99% of every
document. **The remaining slices inherited that multiplier and spent it**: #718
and #716, the band's top two at the time, bought a further 299 between them by
deciding their rules at every node rather than one.

**The carve is no longer a chain, and reading it as one loses work.** The
original ordering assumed a slice becomes `ready` as the one before it lands.
That held until #714, which had **two** successors directly behind it, and #766
has **three**; #715 had four, of which #716, #718 and #719 became `ready` when it
landed while #717 waits on #248 as well. **A slice can also travel backwards, and
then forwards again**: #718 went `ready` → `blocked` when its own grounding
falsified its premise and filed #790 as the enabler it needs, and returned to
`ready` when #790 landed. Both moves were made by reading the *code* against the
falsifying claim, not by reading the dependency's closed state — the round trip
is the worked example of what a `## Depends on` line is for. Relabel from those
lines,
never from the milestone or from the issue numbers' order — and sweep for issues
carrying **no queue label at all**, which is how #773 and #774 sat outside both
queues for a day. **The CLI's own `validate` subcommand, #720, LANDED
2026-09-04** (`f4d8f76`) and moved no lane by construction — `go list -deps
./conformance | grep -c cmd/goxsd8` is `0`. It is the reason this milestone's
count moves independently of its lane, and the 2026-09-05 window is the cleanest
demonstration yet: **three of its four subcommand issues LANDED** — #1223
(`4ab65d6`, exit 4 for an instance the assessment declined to decide), #1229
(`20010ed`) and #1230 (`38ade3e`) — **three more were filed onto it** (#1250,
#1251, #1257), and the milestone's open count did not move at all while
`instance` stayed flat at 11029. **Every M5 issue that entered or left in that
window was `cmd/goxsd8`.** **The roster of open subcommand issues is not written
here.** It went stale twice inside four days — #1260 and #1261 landed, then
#1251 — for the reason the lane figure below is not written here either (#646).
Read it off the queue: `area/cmd` on this milestone. The durable half is the
milestone rule behind that roster, and it is the reason the count reads low: **a
subcommand issue spanning `parse` (M4) as well as `validate` carries NO
milestone deliberately**, so this milestone's `cmd/goxsd8` work is undercounted
here rather than overcounted. Read the count as a floor and never as the lane's
remaining work.

**The lane score is a floor built for soundness, and no jump has ever changed
what the number means.** The lane observes "valid" only for a violation-free
`Result` with nothing unevaluated whose root passes one of the shape gates
`conformance/instance.go` names (#1738, #1808, #1841). Each gate admits only
shapes where the lane gate or the walk decides every applicable clause. Any
other violation-free `Result` DECLINES rather than passing, because `Assess` does
not evaluate `e-validity`'s other conjuncts for it. **Every other passing case is
an expected-INVALID one by construction**, not by measurement, and the failures
that remain are overwhelmingly declines rather than disagreements. The
milestone's remaining slices are what turn declines into decisions.

**Do not read the lane score as a pass rate.** It is the count of documents this
engine can honestly call not-valid. **Read the current figure from the Status
section's table and never from this paragraph** — an absolute figure written
here is stale before the next landing (#646). It grew most because #913
decided `cvc-type` clause 3.1 — the commonest simple-typed-leaf shape the lane
had declined outright — which is the counterpart to #790's lesson, not a
contradiction of it: a slice that decides a *new* rule moves the number far
MORE than its rule count suggests when the declined shape is common, and #913
moved it more than #790's descent did.

**Every suite-VALID `instance` case the lane decides wrong has an owner, and the
suite-INVALID ones it decides valid are a class the subtree gate made.** Read the
counts from the Status section's partition, never from this paragraph. The
suite-valid false rejects are #921's (two `gMonth` cases with an unmodeled
`queried` status); #771 decided the ones whose schema documents only the
instance's own `xsi:schemaLocation` names. The suite-invalid
admissions are cases #1841's gate admits on a `value.ValidateLexical` verdict
inside its trust boundary. Each scores Fail, and none is a false pass. The
18 `MS-Regex` cases among them, each holding an astral code point, are #1899's
permanent suite-expectation divergence.

The decline census that separated harvest candidates from indeterminates
predates every M5 landing from #766 onward and every outside-M5 mover — #909,
#853 and #1116 included — and is not re-derived here. **It is now, by a wide margin, the oldest measurement this milestone still
argues from**, and #786 is the nearest issue to it.

The design constraints are fixed by `validate/doc.go` and PRINCIPLES 8, 11,
13, 14 and 15, and the carve does not reopen them.

### M6 — XPath required subset

CTA restricted subset plus assertion essentials, fail-open with `GAP`
markers, IDC selector and field paths. Dynamic-error direction per
PRINCIPLES 20. Not filed as an epic — speculative epics two milestones out
earn nothing.

**Part of this milestone has already shipped, ahead of it and outside it.**
**#842** landed the §3.12.6 required-subset CTA evaluator on 2026-08-16 at
`3509de6` — pulled forward because M5's `instance` lane cannot decide a
conditionally-typed element without it — and `xpath` stopped being a
`doc.go`-only package. **#861** then corrected its clause-2 error handling and
**#851** gave §3.12.2's inline arm a real anonymous component. Three more
landed on 2026-08-18: **#858** (`d02aa59`, the three cast-shaped constructs),
**#886** (`3867fb5`, `ta-props-correct` clause 2 charged at schema construction
time) and **#887** (`f1250c0`, comparator legality decided from `xpath20.md`
Appendix B.2's generated rows). **All three moved no lane, and all three said
so** — the required subset is now largely built, and building it has not been
what converts cases.

What remains of the CTA subset is **#889** (value-level numeric widening, §B.1
rule 1.1's float→double promotion, which #858 withheld rather than faked) and
**#2631**, the cast-target static error a later decline discards. **#894**
(err:XPST0051/XPST0080, the static remainder #886 did not charge) landed
2026-10-14 at `4914723`, `schema` +1 (`s3_12ii06s`).
**#888**, a cast target that is `xs:QName`, was absorbed by the assertion slice
#2587 (`6f714c3`, 2026-10-13). **#859**, the wildcard `ta-AttrName`
arms, **landed 2026-08-18 at `ea0650a`** — this paragraph carried it as
remaining work for fifteen days, arguing about a stale lease on a branch whose
issue had already closed the same day. **#871**, the §3.12.4 clause 1.1.3
·inherited attributes· merge, landed on 2026-09-25 at `2e9ab84`; #1682 (the
`ref=` use-level `{inheritable}` fallback) now has it as a live reader. Neither
of the two still open (#889, #2631) carries a milestone, which is the same
pattern M4's tail records.

**Assertion evaluation is #1042, the GAP tracker, `blocked` on its slices.** It
owns `cvc-assertion` (§3.13.4.1) and `cvc-assertions-valid` (§4.3.13.3) and
retires the `GAP(validate)` markers **#719** landed on 2026-08-27 at `bd887cd`,
one milestone early, because the `instance` lane must decline every case whose
outcome turns on an assertion. #1042 closes when no assertion decline is left.

**Tier 2 is carved one slice at a time.** Landed: **#2232** (`e3490bd`,
`instance` +8, complex-type `cvc-assertion` over the grammar `CompileCTATest`
parses, attributes typed), **#2245** (`08eb2de`, +1, `$value` and the value
comparators), **#2244** (`01bfdab`, +8, xs:untypedAtomic attributes), **#2267**
(`21311ef`, +12, child-axis paths), **#2243** (`3990401`, unchanged, the
implicit timezone), **#2246** (`9f8d73d`, +11, simple-type
`cvc-assertions-valid` through an injected `value.AssertionEvaluator`),
**#2268** (`7fa21b3`, +19, `fn:count` and `.//`), **#2269** (`43661a5`, +17,
arithmetic), **#2295** (`9af63ae`, +15, the F&O string and sequence core),
**#2298** (`645657f`, unchanged, a fixed value over an asserting type),
**#2340** (`0ec64ec`, +8, `fn:exists`/`fn:empty` and child paths `a/b`),
**#2273** (`47ca5b3`, +4, identity and up-the-hierarchy casts), **#2342**
(`ba56979`, unchanged, a union's own facet), **#2322** (`9bf4e48`, unchanged,
·skipped· subtrees in a count) and **#2339** (`4e4e228`, unchanged, float/double
casts now decline), **#2321** (`747b425`, +3, existence EBV), **#2383**
(`354d3d7`, unchanged, a literal cast that decided wrong now declines),
**#2318** (`2328932`, +6, predicates and `|` inside `fn:count`), **#2320**
(`cb842d0`, +2, `count($value)` and `distinct-values`), **#2387** (`c473241`,
+2, a mixed child's string-value), **#2358** (`610f599`, +2, `fn:string` over a
typed date/time), **#2341** (`5b18339`, +2, `if` in a boolean position),
**#2448** (`b8486b1`, +3, `.` and `to`, replacing the parked #2332), **#2451**
(`1a1922c`, +9, `fn:current-date`), **#2450** (`a6e20db`, +7, `castable as`),
**#2452** (`c7b3054`, +2, `instance of` and `fn:data`), **#2472** (`c895157`,
+3, a string-literal sequence), **#2468** (`ec19d7c`, +2, `.` under
element-only content), **#2453** (`bb84f11`, +2, facet `position()`/`last()`),
**#2473** (`e0c02cf`, +2, `namespace-uri`/`in-scope-prefixes`), **#2442**
(`b79e639`, +1, `fn:concat`), **#2445** (`bc6dedb`, unchanged, `N/*` and
`N[a and b]`), **#2319** (`f819aed`, +6, a quantifier over E's children decided
by attribute or next sibling), **#2522** (`2c089be`, +3, a `preceding::` step in
a nested predicate), **#2520** (`265de89`, +2, a quantifier over an atomized
`$value`), **#2462** (`ad2874a`, unchanged, a Type Alternative's cast
declining an assertions facet rather than deciding it at a zero instant),
**#2446** (`6af2d74`, +1, `fn:sum` over an attribute path), **#2521**
(`f6e9811`, +1, a quantifier over a positional child window), **#2477**
(`3e715c7`, +1, `data(a/b)`), **#2476** (`e4d6086`, +1, `child::N` and `N[k]`
behind `fn:data`), **#2478** (`e77235b`, +1, an AttributeTest under `instance
of`), **#2509** (`dda7940`, unchanged, a typed EBV operand decided by
`ctaCarriedType`), **#2579** (`52342d6`, +2, `fn:doc` raises), **#2578**
(`e63cf8c`, +2, a `comment()` step selects nothing), **#2553** (`d1113f8`,
+1, a bound child's own attributes, with `fn:number` and
`fn:substring-after`) and **#2587** (`6f714c3`, +1, a StringLiteral cast to
`xs:QName`, absorbing #888).
#1042's `## Depends on` lists the open slices and the residue not yet filed;
this paragraph does not repeat them.

**#56 LANDED on 2026-08-28 at `3160813`**, ten days after #719 unblocked it and
`Ratchet: unchanged` as its body predicted. It records the CTA compile-time
withhold into `Result.Unevaluated` under `key-cta-ta-select` (§3.12.4), with no
second type and no `Evaluated bool` — the encoding #719 shipped
(`Rule()`/`Loc()`/`Msg()`, `Result.Unevaluated()`), reused
rather than paralleled (STYLE D3), exactly as #842's warden pre-flight had ruled
on D3. **Surface: none new.** STYLE P3's fail-open discipline is only honest if a
fail-open answer is distinguishable from a real pass, and both of this
milestone's fail-open channels — the assertion sites #719 collects and the CTA
withhold #56 records — now reach the same slice under their own rule IDs.

**Its first consequence was a documentation defect, not a code one.**
`validate/doc.go`'s Contract states that an empty `Violations()` beside a
non-empty `Unevaluated()` is not a pass, while README's validation snippet — the
module's only working one, since `validate` ships no runnable `Example` (#1088)
— named `res.Err()` as the sole incompleteness signal. #56's landing is what
made that reachable on an ordinary conditionally-typed document rather than only
on one carrying an assertion. **#1122** landed the fix at `a458893`; the
snippet's remaining wording is #1292's.

### M7 — XPath 2.0 growth

Grammar completion toward full XPath 2.0 plus the F&O function library
(`docs/specs/md/xpath20.md`, `xpath-functions.md`). **`xpath` lane.**

### M8 — JSON instance adapter

`validate/jsonsrc` mapping JSON onto the abstract infoset. **`json` lane**
— curated cases; the W3C suite has no JSON lane.

### M9 — Codegen — done

Deterministic emission, namer, sealed choice sums, multiple schemas to
multiple output dirs, golden-file tests. Its exit sentence (#3234, #3235
and #3243 closed) fired on 2026-11-01, with `go tool gencensus` declining
only the permanent `struct-value recursion`. Open residue is defects and
docs, banded like any product issue.

### M10 — Codec

Runtime path plus generated fast path; differential tests (identical
values, identical error rule IDs) and `testing.AllocsPerRun` budgets.
Generated capability-view readers. The public `value.Emitter` API freezes
here.
**M10 exits when `go tool fastcensus` reads 0 in both of its defect rows,
no declining condition or punt shape holds five or more cases without a
ruling that keeps them, and no defect of `codec` or of a generated fast
file is open.** A row under five is residue: its issue stays open and
unbanded. `value.Emitter` and `value.ScopedEmitter` freeze on that
landing, so #4793 and any change #4686's ruling asks of them come first.
Its first slice, #3291, landed `codec.Decode` for README's `order.xsd`
shapes and declines every other construct; #3299 lifted value
constraints and `xs:anyURI`. Its measure is `go tool decodecensus`
(#3292), which decodes the suite's instances into their generated types,
read the way `gencensus` reads M9. Further slices are filed from that
census's first-decline table, largest first, passing over a row a ruling
holds: an xsi:type on a concrete selected type is refused permanently
(`codec/doc.go`; #3291's ruling R5).
The decode slice is finished: #3770 and #3764 landed, and every other
row of that table is held by a ruling or a grounding. **Canonical encode
is the next deliverable** (#3792's ruling). #3796 landed its first slice,
`codec.Append` for README's `order.xsd` shapes and `xs:double`
(`4a72d1e7`). Its measure is `go tool encodecensus` (#3792), which
re-encodes what `decodecensus` decodes, re-validates it and re-decodes it
to the same value; it landed as `f1d03f9a`. Further encode slices are
filed from its first-decline table, largest first, as decode's were:
#3865 landed "a list simple type" (`1245ee79`) and #3896 the decimal and
boolean primitives (`769f99c7`), and #3902 the nine date, time and duration
primitives (`d3b7b440`). #3935 landed xs:hexBinary,
xs:base64Binary, xs:anyURI and xs:float (`3eaae1c7`) and #3930 a choice
occurring once (`22abc961`). #4036 walked encode off Decode's binder
(`7ddb16e3`). #4035 landed an element particle of complex type
(`2a7850de`), #3998 an `<element ref>` (`93c2cfba`), #4005 xs:QName and
xs:NOTATION (`7eea633f`) and #4004 xs:precisionDecimal (`7177d8cb`).
#4038 landed a skip wildcard particle (`614efcdb`), #4039 a union
(`34020528`), #4050 xs:anyType (`8765600d`), #4075 an occurrence field
(`fb9bb794`), #4040 identity constraints (`dd4f9ba6`), #4051 simple
content (`43595a7c`), #3971 a flattened particle (`23945905`) and #4056 a
substitution-group head (`7d9a53d0`). #4124 put the element's namespace
bindings on AnyType (`1134a5e1`), #4156 landed a qualified attribute use
(`dd73de3d`), #4157 xs:ID and xs:IDREF (`940c7615`), #4158 an all group
(`afd9412a`), and #4142 and #4143 the XSI attributes held content may
carry (`eb148459`, `2d81e1d1`). #4125 landed strict wildcard matches
and element-side governed content, assessed (`b2689e62`), #4185 a complex
type with {assertions} (`773ffe5b`) and #4186 an {open content}
(`6c559801`). #4232 landed a nillable declaration's `Nillable[T, A]`
(`df5db1ae`) and #4251 a simple type with an assertions facet
(`05ae5379`), and #4290 an element of an abstract complex type
(`012eebcc`), and #4296 a no-namespace xs:QName under an element in a
namespace (`1fe34b22`), the last row that was not by design. No liftable
encode row is left: each remaining row is by design or names its holder.
#3863 added `codec.CheckAppend`, Append's start-up check, and #3898
`codec.ErrInvalidValue`, Append's item 6 class; #4119 added
`codec.ErrUndeclaredElement` and `codec.ErrAbstractElement`, which mark
the CheckDecode and Append refusals of an undeclared or abstract name
(`fb09ff43`). **The generated fast path is the next deliverable.**
#4293 ruled its first slice (`c693fde2`): `value.Emitter` declared on
`value.Mapping`, strict's `xs:boolean` as the first emitted construct,
held to `codec.Decode` by a committed differential, which #4317 landed
(`296b59ac`). #4318 landed the bounded integer builtins (`eb09075c`).
#4319 ruled the document-level entry point, the byte-window reader and
`codegen.Target.Backend` (`9f063e9e`), and filed the slices in order:
#4389 (`Generate` writes the fast file), #4390 (`DecodeOrder`), #4391
(leaves as children and attributes), #4392 (`AppendOrder`), #4393
(`EmitAppend`) and #4394 (`gen` and README). #4389 landed
(`1a0f3e67`) and #4390 (`5bb85df1`). D2 admitted `order.xsd`'s shape
alone, so #4455, #4456 and #4457 widen the element-only admission, each
held by its own seed table. #4392 landed `AppendOrder` (`6ec9371d`) and
#4391 the leaves (`418ca003`); #4456 (`2fed27c5`), #4457 (`dabe1256`)
and #4455 (`c2319312`) landed the three widenings. #4393 landed
`EmitAppend` (`6cefdd45`) and #4394 `gen` and README (`29549fc1`), ending
the chain. #4502 (`910da62d`), #4501 (`1f16f1d0`) and #4505 (`944926de`)
landed admission slices filed from the census below, and its largest rows
file the next ones: #4532 and #4533 a list's pattern and enumeration
(`ecd3384e`, `72e8fc0c`), #4536 the exclusive bounds (`6b053a28`) and
#4563 the xs:string family's whiteSpace and length (`55dbe2b7`), and
#4582 its pattern facets (`61243ff2`). #4595
landed the eight date and time datatypes through strict's temporal
Emitter (`d56abb81`). #4596, #4597 and #4598 landed the numeric
enumeration, digits and pattern facets (`2dc3211f`, `8a74cfa3`,
`38652896`), and #4583 string enumeration (`3fae12a6`). #4600, #4604,
#4629, #4630, #4631, #4605 and #4632 landed the ID family, the date and
time bounds, the binary, float and anyURI types, xs:duration and the
bool, duration and date and time patterns (`373a061a` to `9a130ec4`).
That left the leaf types nearly spent, and the largest rows structural.
#4665 landed empty content (`b068671b`), #4666 `<element ref>` particles and
complex-typed children (`9717f291`), #4633 the date and time enumeration
(`45d69e43`), #4636 a strict wildcard wrapper (`fd061582`), #4653
xs:duration's bounds and enumeration (`6b3498d0`) and #4651 its two
subtypes (`0ca02ab0`). #4675 landed a nested empty-content child, #4667 a
choice occurring once (`2884503a`), #4709 and #4710 a root {attribute
wildcard} and its declared matches (`a663fbd7`, `175f3d4d`), and #4721 and
#4722 xs:dateTimeStamp's facets and explicitTimezone (`0542ecaf`,
`dd6139a9`). The fast path's measure is `go tool fastcensus` (#4485,
`de8ac129`): of the cases `encodecensus` reads decoded, those a generated
`Decode<N>` decodes equal to `codec.Decode`, and the rest by declaration
shape and, since #4735 (`de9b8298`), by the condition fast admission
declined on, largest first, which ranks the admission slices by yield.
codec and codegen each encode the XSD→Go mapping today. #3530 gave it one
home, `internal/goshape`; #3538, #3578, #3540, #3587 and #3557 moved the
splice, attribute-field, shape, flattening and atomic-type rules there, and
#3541 the datatype structs' fields, retiring codec's 13 mirrors. #3556 kept
codec's `groupPath`, its doc pointing at codegen's rule; #3588 re-checked it
against codegen's key and pinned it (`TestDecodeNestedOccurrenceGroupPath`).

### M11 — BER instance adapter

`validate/bersrc`. **`ber` lane** — curated cases.

### M12 — Native backend completion

`builtin/native` mappings and emitter, backendtest green, performance
pass. #4493 ruled the first slice: `native.New` is `value.Override`
over `strict.New`, with an unexported partial mapping xs:long and
xs:unsignedInt to int64, each Mapping carrying an Emitter; codegen and
codec need no change. Its chain: #4511 (backendtest integer vectors, and
Run skips an unmapped derived type; landed `57e3f2f8`) → #4512
(`native.New`, the first exporting slice; landed `90f0ef79`) → #4513 (the
unbounded integer family under Datatypes §5.4: arm (C), native declines
it and xs:unsignedLong; landed `ffe27619`). #4512's follow-ups are #4568
(the rule a lexical beyond int64 is charged: the `cvc-datatype-valid`
umbrella ruled permanent, landed `b0c496da`), #4573 (pinning rows, landed
`38483da6`), #4574 (pinning rows, landed `1f413adc`), #4545 (`Run`
certifies a backend's Emit and EmitAppend functions, landed `10ff22af`) and
#4584 (`Len`'s unit, landed `e93806d9`). #4645 added order and identity
pairs to `Run` (`9991cdbb`). #4686 (Emit's value against codec's
conversion) and #4678 (the widest-space discipline) own the two
`GAP(backendtest)` markers left. The 2026-12-10
backend-author libuser round filed #4628 (the backend-author docs) and
re-scoped #1006 (a caller-owned certification test). The 2026-12-14
round's findings landed as #4701 (the backend author's path in `go doc`
and README, `ea6d6aee`) and #4702 (a deviating backend certifies by
withholding its mappings and declaring them `Absent`, `397432b0`);
#4696 (`26ce874b`) and #4611 (`20edae49`) closed two `Run` defects, and
#4725 compares a native union's enumeration in the ·primitive· value space
(`3db99038`). The other
`native/doc.go` families wait on #5040, which rules `time.Time` for the
date and time types or closes M12 at the int64 family.

## v1.0 — the stability line

1.0 is declared by a human, not by a milestone rollover (expected after
M12). Until then **pre-1.0 mobility** applies: interfaces, package
boundaries and exported names move freely whenever the steward's audit
finds a better placement, and the ratchet and the gate are the only
compatibility promises. After 1.0, exported-surface changes require a
deprecation path and a compatibility argument, and the audit's posture
flips from "move it now" to "guard the surface". Narrower freezes may land
earlier where a milestone says so — `value.Emitter` at M10.

## Non-goals

- Schema mutation and editing APIs.
- XSD 1.0 compatibility quirks — this is an XSD 1.1 processor.
