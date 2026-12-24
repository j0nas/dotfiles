# Breaking bottlenecks

## 1. Measure before choosing

When something is too slow, too dear or takes too much work. Do this step yourself or with one cheap agent, in well under an hour. Look at where the time, money or tokens really go: CI and command logs, git history, profiles, runs of your own. Look at what holds the machine's memory and CPU too; one wasteful check can slow everything else for a day.

For each candidate write down: the number now, the command that measures it, how often it is paid, and what it blocks.

## 2. Choose one to three, and give each a number

- **The target** is 10 to 100 times better than now, in one number, from real work. "Faster" is no target; "a finished branch is on main in 10 minutes, sixty times a day" is.
- **Leave out what tuning would settle**; that is an ordinary task.
- **Check the shape first.** A factor of ten exists where the same cost is paid again and again. Where the work is a long tail of things that each need their own solution, no redesign removes it: sample 20 cases, and if fewer than half share a cause, choose something else.
- **Judge what can be judged.** If the number is noisy (win rates, conversion, model quality), first say how large a sample shows the effect you want, and give the agent that size.
- **Keep the measure out of reach.** The agent doesn't own the script that measures, and part of the real work it is judged on is held back from it. A gain that shows only on what it has seen is no gain.
- **One owner per area**: name the files and tools each agent may tear down, with no overlap.

Show the user a table: bottleneck, now, target, who, estimated cost. Then go on without waiting; the user asked for the round by starting it. Ask once only if it would take more than is left of the 5-hour window or half of what is left of the week, or if an agent would have to touch production, data or anything outside the repo.

## 3. Brief and run

One agent for each bottleneck, by [brief.md](brief.md) and "Running agents" in SKILL.md. A step that helps by itself is merged at once, so the gain arrives before the agent is done.

## 4. Judge

An agent is done at its number, or when it can say by how much it falls short and what stands in the way, with its measure. Check the number yourself with the command from step 1, on the merged main branch and on the work that was held back, and be able to say what the number really counted. Then look for what the round moved elsewhere: slower checks, a larger build, work that now fails later.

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
