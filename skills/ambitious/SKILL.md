---
name: ambitious
description: Take something on with far higher ambition than usual ("the poteto method") — a round of agents with targets that sound delusional against whatever holds a project back, or one product, design, page, tool or piece of code redone from its purpose. Costly, so only when the user asks for it (/ambitious, "a poteto round", "redo this properly").
argument-hint: "<what to take on> [plan only]"
---

# Ambitious

After Lauren Tan (@poteto): a prompt should feel "a little delusional" ([where that is quoted](https://chaseai.io/blog/ambitious-prompting-technique)).

A model works at the size it is asked for. Asked to improve something, it takes ten percent off and is done. Told that a factor of ten is hidden in there, that another ten percent is a failure, and that it may tear down the whole area to find it, it stops tuning and asks why the thing is done at all. The large gains come from that question. Three from the first rounds, on a Rust project in December 2026:

| Asked for months | Asked in the round | What came of it |
|---|---|---|
| Merge the next branch, and mend the merge script | "A finished branch is on main ten minutes later, checked, without anybody doing anything, sixty times a day" | Nobody merges any more, a queue does. 224 minutes became 3 |
| Shorter prompts and better documents for the agents | "The first right change after 10,000 tokens instead of 107,000. Thirty changes to the prompts left that number where it was, so don't add the thirty-first" | No agent for small changes: a program finds the code and asks a model without tools. $10 became $3.40 |
| The next twenty items on the list | "A thousand more by tonight. Twenty at a time is the wrong way round: look at all 2,112 at once" | A service sorts the list by what items have in common and works through it day and night. 15 an hour became 310 |

None of these agents was told the answer. Each was told what the world looks like when it is solved, how far off today is, and that everything in between was theirs.

## What carries it

1. **Start from what annoys the user.** "We're not going fast enough" is a better start than a feature list, and it goes into every brief in those words. Then dig until you know where it hurts, with numbers: transcripts, logs, history, a run of your own. A brief from somebody who hasn't looked is only loud.
2. **Say the goal as a finished world**, in the present tense, with a number: what is true, how often, and who no longer has to do anything. Put today's number right behind it. If you are sure it can be reached, it is too low.
3. **Turn the problem around in one sentence.** This is your part, and the best line of the brief. It says what the thing really is ("these two modules are the same grammar, written twice, by hand"), or that the approach is at fault ("thirty changes didn't move it"), or asks what a step is for ("if every commit on this branch is good, why is there a second branch?"). Until you have that sentence you haven't looked long enough.
4. **Hand over a whole area with the right to throw it away**, your own tools, habits and role included. Give directions nobody has tried as things to think about, never as orders. The agent decides, and says what it decided.
5. **Real work is the test.** The new way does two hundred real items, takes over the live queue, prints the real part. The gain arrives while the agent is still building, and what doesn't work shows the same day.
6. **Let it compound.** Every step that helps goes into use at once, so the others in the round work with it. An agent that reaches its number asks what is in the way now, and the next round is made of those answers.
7. **What was right stays right.** Plant faults and show that the checks still catch them. A mistake found on the way becomes impossible (a type, a lint, a test) before it becomes advice.

## Which way

- **The whole isn't where it should be**: a project, a product or a way of working is too slow, too dear, too much handwork, or simply not good enough, and several things are in the way. Follow [round.md](round.md).
- **One thing should be far better**: a product, a design, a page, a tool, a text, a module that an older model or a hurried week left behind. Follow [redo.md](redo.md).
- **Unclear**: ask what would make the user say "that is a different thing altogether", and go by the answer.

Without an argument, ask what to take on. "plan only" stops when the goals, their numbers and the turning sentences are on the table.

## Size and cost

- **Agents**: one for each separate thing in the way. With quota to burn that was six at once, and the momentum was worth it. Otherwise two or three, the most repeated cost first. Fewer if they build on the same machine.
- **Model**: the strongest Opus at `xhigh` while the design is open. Never `max`: it often does worse. Once the design stands and the rest is building, start again with an empty context on Sonnet at `high`, for about a third of the price per token.
- **Contexts**: this is where the money went: on the busiest day of the first rounds, 60% of the cost was agents reading their own long contexts again. So at 120,000 to 150,000 tokens an agent writes its state into its notes, commits, and starts again empty. Near a quota limit all of them do that and stop, before the limit cuts them off.
- **Pace**: load `/quota-pacing` first, where it exists, and log each agent. An `xhigh` one takes 20 to 40 points of a 5-hour window over some hours.
- **Own worktree each** (in T3 Code: `delegate_task` with `isolation: "worktree"`), merging the main branch at every step.

Save on contexts, on the number of agents and on the model for the building. Leave the goal and the freedom at full size: a cautious brief costs as much and brings back the ten percent.

## With the user

Starting this is the go-ahead, so work without asking for permission at each step. Two things are theirs: the pick between designs where taste or customers decide, shown side by side; and anything that reaches production, money, other people or what is already in use. Ask once too if the work would take more than is left of the 5-hour window or half of what is left of the week.

## Keep the method lean

Leave out a step that adds nothing to the case at hand, and say so. When a newer model does without one, take it out of this skill.

Sources beyond the one above: Anthropic on [harness design](https://www.anthropic.com/engineering/harness-design-long-running-apps) (critics, criteria, rounds), Felix Rieseberg's [tutorial on ambition](https://felixrieseberg.com/how-to-be-more-ambitious-a-tutorial-for-humans-with-models), and two descriptions of how Lauren Tan works, of her [pstack](https://flaviocopes.com/pstack/) and of [a talk](https://redreamality.com/blog/lauren-tan-poteto-trust-before-parallel/).
