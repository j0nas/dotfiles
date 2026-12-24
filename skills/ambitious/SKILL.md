---
name: ambitious
description: Run an ambitious round ("the poteto method") on the current repo — measure the real bottlenecks, give each a target that sounds delusional (10 to 100 times better), and let a few strong agents redesign their way there with proof. Costly, so only when the user asks for it (/ambitious, "a poteto round").
argument-hint: "[goal or area] [agents, default up to 3] [plan only]"
---

# An ambitious round

After Lauren Tan (@poteto): a prompt should feel "a little delusional" ([where that is quoted](https://chaseai.io/blog/ambitious-prompting-technique)). Asked for 10% faster, a model shaves margins; asked for 100 times faster, it has to ask how the thing would look if it were built today for that number alone. The rest of the method keeps that honest: one number, measured before and after on real work, and proof that nothing broke.

The argument is the goal ("the test suite", "onboarding a customer", "what each change costs"). Without one, find the goal from the repo's docs, backlog and history, and say which you took. "plan only" stops after step 2.

## 1. Measure before choosing

Do this yourself or with one cheap agent, in well under an hour. Look at where the time, money or tokens really go: CI and command logs, git history, profiles, runs of your own. Look at what holds the machine's memory and CPU too; one wasteful check can slow everything else for a day.

For each candidate write down: the number now, the command that measures it, how often it is paid, and what it blocks.

## 2. Choose one to three, and give each a number

- **The target** is 10 to 100 times better than now, in one number, from real work. "Faster" is no target; "a finished branch is on main in 10 minutes, sixty times a day" is.
- **Leave out what tuning would settle**; that is an ordinary task.
- **Check the shape first.** A factor of ten exists where the same cost is paid again and again. Where the work is a long tail of things that each need their own solution, no redesign removes it: sample 20 cases, and if fewer than half share a cause, choose something else.
- **Judge what can be judged.** If the number is noisy (win rates, conversion, model quality), first say how large a sample shows the effect you want, and give the agent that size.
- **One owner per area**: name the files and tools each agent may tear down, with no overlap.

Show the user a table: bottleneck, now, target, who, estimated cost. Then go on without waiting; the user asked for the round by starting it. Ask once only if it would take more than is left of the 5-hour window or half of what is left of the week, or if an agent would have to touch production, data or anything outside the repo.

## 3. Brief

Fill in [brief.md](brief.md) for each agent. Its fixed parts are what made the difference, so keep them; what you write is the goal, the measurements, the target, the ideas (marked as ideas) and what may not break. Point at files instead of retelling them. Never claim a measurement or an expert's opinion that doesn't exist: the brief says "as if", and means it.

## 4. Run

- **Model**: the strongest Opus at `xhigh` for the redesign. Once the design stands and the rest is building, finishing or fixing, start again with an empty context on Sonnet at `high`: about a third of the price per token, and it finished most of what Opus had designed in the rounds below.
- **Cost**: load `/quota-pacing` first, where it exists, and log each agent. One such agent takes 20 to 40 points of a 5-hour window over some hours. Seven at once took 44% of one in 40 minutes, so three at most, fewer if they compile on the same machine.
- **Own worktree each** (in T3 Code: `delegate_task` with `isolation: "worktree"`), merging the main branch at every step. Steps that help by themselves are merged at once, so the gain arrives before the agent is done and nothing big waits at the end.
- **Contexts**: at 120,000 to 150,000 tokens the agent writes its state into its notes, commits, and starts again empty. Most of what long agents cost is their own context, read again with each answer.
- **Near a quota limit**, have every agent do the same and stop, before the limit cuts it off. Builds, simulations and checks that need no model go on meanwhile.
- **Answer questions fast**, and read the results, not the transcripts.

## 5. Judge

An agent is done at its number, or when it can say by how much it falls short and what stands in the way, with its measure. Check the number yourself with the command from step 1, on the merged main branch. Then look for what the round moved elsewhere: slower checks, a larger build, work that now fails later.

Tell the user in one table: bottleneck, before, target, after, what it cost; then what fell short and why. Say whether another round would pay: usually yes while the next bottleneck is a repeated cost, no once the best target left is under a factor of three. Put what was learned about the way of working where the repo keeps such things.

## What the first two rounds gave

Twelve agents on one Rust project, December 2026, as a guide to what to expect:

| Bottleneck | Before | After |
|---|---|---|
| Finished branch to main | 224 min | 3 min |
| Coverage added per hour | 10 to 20 | about 310 |
| Cost of a small, bounded change | $10 to 11 | $3.40 (target $1.10) |
| One comparison by simulation | | 4.3 times cheaper |
| A long tail of special cases | 0 of 200 | 20 of 200 (target 150): wrong shape |

Few reached the full target, and most still ended several times better than they began. The gains came from redesigns: a queue in place of a person merging, a program calling a model in place of an agent with tools.
