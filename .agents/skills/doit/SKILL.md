---
name: doit
description: Runs the user's full actionable workflow from prompt to committed change. Use only when the user invokes /doit. Questions until the request is consistent, writes a numbered reviewable plan, implements it with a cheap model, then archives and commits after explicit approval.
disable-model-invocation: true
---

# Do It

Manual skill. Run it only when the user invokes `/doit`.

Project docs: the human-readable `/doit` guide is [docs/development.md](../../../docs/development.md). Working drafts stay in `docs/drafts/`; archived plans stay in `docs/plans/`.

## Scope

In scope: actionable work, including docs. A mixed request such as "explore this and change that" is in scope because the change makes it actionable.

Out of scope: standalone exploration and research.

If the prompt is empty, or the request is standalone exploration or research, ask what actionable change the user wants.

## Workflow

1. The user inputs a prompt: `/doit I want to blah blah to rendered as foobar`
2. The agent questions the user and finds out the details and edge cases. User's answers must not contradict each other. Ask questions in groups of 3, tell how many questions left in every message. You are allowed to add more questions while discovering user's intentions. Repeat until all answers are consistent and you have everything you need to write the plan.
3. Assign the next plan number, come up with a good name, and write down a plan. It MUST be user human-readable and executable by an agent. The plan MUST contain all the decisions made and intentions behind every every single of them. The last chapter should be a TODO list that tracks the implementation progress and steps to be done.
4. Once the plan is written, ask the user for a review, iterate with the user until you both are satisfied.
5. Spawn a sub-agent with a cheap model that strictly follows the plan and implements it.
6. Once done, ask the user for review, iterate with the user until you both are satisfied. If the code drifts from the original plan, update the plan.
7. Once approved, archive the plan under `docs/plans/` with the same filename as the draft, and then commit.

## Questioning

- If the prompt is already complete and consistent, skip questioning and write the plan.
- If a decision has no justification, treat it as "user wants this just because". Do not ask for a reason.
- If fewer than 3 questions remain, ask only those remaining.
- Answers must not contradict each other. If they do, ask the user to reconcile them before planning.

## Plan numbers

Every plan has a four-digit number, zero-padded, starting at `0001`.

To assign the next number, scan `docs/drafts/` and `docs/plans/` for filenames that start with `NNNN-`. Use one higher than the largest number found. If none exist, use `0001`.

The plan id is `PLAN-NNNN`, for example `PLAN-0001`.

## Plan

Write the working draft to `docs/drafts/<NNNN>-<plan-name>.md`. Create `docs/drafts/` and `docs/plans/` if they are missing. Leave the draft uncommitted.

Use a short kebab-case `<plan-name>`. Example: `docs/drafts/0001-merge-pull-requests.md`.

The first line of the plan is the numbered header:

`# PLAN-0001 Merge pull requests from the notification list`

The plan must be human-readable and executable by an agent. Include:

- Goal
- Decisions and the intention behind each one
- Implementation notes the implementer needs
- A final TODO list that tracks progress

Ask the user to review the draft. Iterate until both of you are satisfied. Do not implement until the user gives explicit approval, such as "approved", "LGTM", or "ship it".

## Implementation

After plan approval:

- Spawn a sub-agent with the cheapest available model and low reasoning.
- Let the current harness decide how to spawn and run that sub-agent.
- Give the implementer the full approved plan, including the `PLAN-NNNN` id. The implementer must strictly follow it.
- Documentation comments on code the plan adds or changes must name that plan. Example: `// Handle - does <this>, was implemented as part of PLAN-0034 and then refactored as part of PLAN-1234`
- When changing code whose docs already name earlier plans, keep those ids and append the current plan.
- The implementer runs the project's tests and linter. If the project has no linter yet, skip lint and say so. For user-visible UI changes, also do a smoke test in the browser.
- If the implementer cannot finish, stop and tell the user.

## Review, archive, commit

Ask the user to review the finished work. Iterate until both of you are satisfied. Approval must be explicit, such as "approved", "LGTM", or "ship it".

If the code drifts from the plan, update the plan so it matches the approved result.

After approval:

1. Move the draft to `docs/plans/`, keeping the same filename. `docs/drafts/0001-merge-pull-requests.md` becomes `docs/plans/0001-merge-pull-requests.md`.
2. Make one commit that contains the implementation and the archived plan.
