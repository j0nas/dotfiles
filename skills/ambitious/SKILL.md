---
name: ambitious
description: Take something on with far higher ambition than usual ("the poteto method") — redo a product, design, page, tool, document or piece of code from its purpose instead of patching what is there, or break a bottleneck by a factor of ten or more. Costly, so only when the user asks for it (/ambitious, "a poteto round", "redo this properly").
argument-hint: "<what to take on> [plan only]"
---

# Ambitious

After Lauren Tan (@poteto): a prompt should feel "a little delusional" ([where that is quoted](https://chaseai.io/blog/ambitious-prompting-technique)). Asked to improve something, a model polishes what is there. Asked for something that sounds out of reach, it has to ask how the thing would look if it were made today, for its purpose alone. That holds for how good a thing is as much as for how fast.

Whatever it is used on:

1. **Set a bar that sounds delusional**, and make it checkable. If you are sure you can reach it, it is too low.
2. **Start from the purpose.** What exists now is evidence of what is needed and what went wrong. It is not the starting point.
3. **Differ in the idea before polishing one.** Three ways that could reach the bar, one of them from nothing.
4. **Judge the real thing with fresh eyes**, used the way it will be used, and go on until the bar is met. Whoever made it doesn't judge it. The first version that works is the halfway point.
5. **Prove it, and take away.** Nothing that had to keep working broke, what went wrong on the way can't go wrong again, and what the new one makes needless is gone.

## Deeper, not bigger

Before planning or briefing, answer these in a few lines each; the answers go into the page or the brief. (From Felix Rieseberg's [tutorial on ambition](https://felixrieseberg.com/how-to-be-more-ambitious-a-tutorial-for-humans-with-models).)

- **Up**: what does the user want to happen after this is done? Would something else get them there better?
- **Down**: what would a leading professional do here that nobody asked for? Which methods and tools, by name, and what is the rawest material to work from (the data, the measurements, the thing itself, not a summary)?
- **Across**: say the job as a verb instead of a noun, and see who else does that for a living. A review is getting busy people to believe a story about cause and effect.
- **Proof**: what outside the model would show that the result is right?

Ask for what an expert does, never for the voice of one: told to be a professional, a model often changes its vocabulary and keeps its method.

## Which way

- **A thing that should be much better**: a product, a design, a page, a tool, a text, a module that an older model or a hurried week left behind. Follow [redo.md](redo.md).
- **A cost that should be much lower**: time, money, tokens, steps somebody does by hand. Follow [bottlenecks.md](bottlenecks.md).
- **Both or unclear**: ask what would make the user say "that is a different thing altogether", and go by the answer.

Without an argument, ask what to take on. "plan only" stops when the bar and the ways to it are on the table.

## With the user

Starting this is the go-ahead, so work without asking for permission at each step. Two things are theirs: the pick between designs where taste or customers decide, shown side by side and never only described; and anything that reaches production, money, other people or what is already in use. Ask once too if the work would take more than is left of the 5-hour window or half of what is left of the week.

## Running agents

- **How many**: one is often enough. At most three at once, fewer if they build on the same machine; seven at once took 44% of a 5-hour window in 40 minutes.
- **Brief** each with [brief.md](brief.md). Its fixed parts carry the attitude, so keep them. Point at files instead of retelling them, and never claim a measurement or an expert's opinion that doesn't exist: the brief says "as if", and means it.
- **Model**: the strongest Opus at `xhigh` where the design is decided. Never `max`, however ambitious the task: it often does worse. Once the design stands and the rest is building and finishing, start again with an empty context on Sonnet at `high`, for about a third of the price per token.
- **Cost**: load `/quota-pacing` first, where it exists, and log each agent. An `xhigh` one takes 20 to 40 points of a 5-hour window over some hours.
- **Own worktree each** (in T3 Code: `delegate_task` with `isolation: "worktree"`), merging the main branch at every step.
- **Contexts**: at 120,000 to 150,000 tokens the agent writes its state into its notes, commits, and starts again empty. Most of what long agents cost is their own context, read again with each answer. Near a quota limit all of them do the same and stop, before the limit cuts them off.

## Keep the method lean

Each step here stands for something a model couldn't be trusted to do alone when it was written. Leave out a step that adds nothing to the case at hand, and say so; when a newer model does without one as well, take it out of this skill, one at a time.

Sources beyond those linked above: Anthropic on [harness design](https://www.anthropic.com/engineering/harness-design-long-running-apps) (critics, criteria, rounds), and two descriptions of how Lauren Tan works, of her [pstack](https://flaviocopes.com/pstack/) and of [a talk](https://redreamality.com/blog/lauren-tan-poteto-trust-before-parallel/) (comparing designs, proof, taking away).
