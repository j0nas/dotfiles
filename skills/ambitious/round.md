# A round

Several things stand between a project and where it should be. Each gets a goal that sounds delusional and an agent that owns it, all at the same time, while the normal work goes on beside them.

## 1. Find what is in the way

Do this yourself, in about an hour, because the briefs live off what you see here. Read the records: transcripts, CI and command logs, git history, bills, complaints, a few runs of your own. Look for

- where the hours, the money or the tokens really go, and what waits for what;
- what somebody does by hand every time, you included;
- **what was improved again and again and didn't move**: the approach is wrong there, and nobody has said so yet;
- what holds the machine's memory and CPU, since one wasteful check can slow everything else for a day;
- for a product: where people give up, and what makes them choose something else.

Write down for each: the number now, the command or observation behind it, how often it is paid, what it blocks.

## 2. Turn each one around

For each, write the finished world, the number, and the sentence that changes what the problem is. Questions that led there before:

- Who or what does this now, and why does anybody?
- What is made twice, or worked out anew each time and thrown away at the end?
- What would we do if there were two thousand of these instead of the next twenty?
- What is this step for, if the one before it did its job?
- What could be asked once, for everybody, instead of in each place?

Two tests: somebody who works on it would object to the sentence, and tuning can't reach the number. The target is 10 to 100 times better than now, or a state that people in the field would call impossible, and it can be checked.

## 3. Choose

- **Check the shape.** A factor of ten exists where the same cost is paid again and again. Look at 20 real cases: if fewer than half share a cause, no redesign removes it. In the second round "special cases are put together from shared parts" reached 20 of 200, because nearly every case needed something of its own.
- **Check that it can be judged.** If the number is noisy (win rates, conversion, model quality), say first how large a sample shows the effect, and give the agent that size.
- **Keep the measure out of reach.** The agent doesn't own the script that measures, and part of the real work it is judged on is held back from it.
- **One owner per area**: name the files and tools each may tear down, with no overlap.

Show the user a table (what is in the way, now, target, who, estimated cost) and go on without waiting.

## 4. Let them loose

Brief each by [brief.md](brief.md), and start them together. Then:

- **Put every step that helps into use within the hour.** In the first round the merge queue made every other agent's work arrive faster while they were still at it.
- **Pass finds around.** One agent saw that a single tool took 14 GB to build; the whole machine had been slow because of it.
- **Look at each number after the first step, or after two hours.** Give the quota to what moves. Where the shape turns out wrong, stop, keep what helps, and say so.
- **Leave the design alone.** Send facts they can't know; keep your opinions.

## 5. Judge

An agent is done at its number, or when it can say by how much it falls short and what stands in the way, with its measure. Check the number yourself on the merged main branch and on the work that was held back, and be able to say what it really counted. Look for what the round moved elsewhere: slower checks, a larger build, work that now fails later.

Tell the user in one table: what was in the way, before, target, after, cost; then what fell short and why.

## 6. The next round

Its goals are in the reports: what is in the way now, and what became possible. The second round's best agent took a program the first round had built to do one job and made it a service that ran for days. Another round pays while the next thing in the way is a repeated cost, and no longer once the best target left is under a factor of three. A hundred small, separate problems are ordinary work. Put what was learned about the way of working where the repo keeps such things.

## What the first two rounds gave

Twelve agents on one Rust project, December 2026:

| In the way | Before | After |
|---|---|---|
| Finished branch to main | 224 min | 3 min |
| Coverage added per hour | 10 to 20 | about 310 |
| Cost of a small, bounded change | $10 to 11 | $3.40 (target $1.10) |
| One comparison by simulation | | 4.3 times cheaper (target 10) |
| A long tail of special cases | 0 of 200 | 20 of 200 (target 150): wrong shape |

Few reached the full target, and most still ended several times better than they began.
