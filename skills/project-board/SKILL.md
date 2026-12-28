---
name: project-board
description: Process the notes and answers Jonas left for Claude on his project board (project-board, the kanban over ~/Desktop/projects): act on each one, update the project's tasks and documents, and answer it. Also for starting or restating a project's card. Triggers on "process the board", "process the dashboard", "go through my board notes/comments", "what's queued on the board".
---

# Processing the project board

The board (`project-board`, alias `board`) is a kanban over `~/Desktop/projects/<category>/<name>`. It stores nothing: each project has a Backlog.md backlog, with a file per task in `backlog/tasks/` and its status, summary and where it stands in `backlog/docs/Project.md`. The backlog rule says how tasks are kept; `project-board --help` has the commands and how the next task is picked.

From a card's drawer, under "Notes for Claude", Jonas leaves notes. Each is a task labelled `note` in that project, waiting until he asks for a pass over them: a correction to the card, something to write down, a change of status, a question. It is queued, acted on and answered, and the answer shows on the card.

An answer Jonas gives on the board to a question on a task (`backlog task ask`) joins the same queue, and stays there until `@claude` comments on the task or asks something more, or the task is done.

## The routine

1. `project-board notes` lists the queue by project, each note with its task id, the replies so far and the folder to run `backlog` in, and each answered task with the questions and answers. Nothing queued: say so and stop. A note marked `asked` waits for Jonas, so leave it.
2. For each project, `project-board show <project>` prints the card, its tasks and its scanned facts (docs, git, session log, vault note). Then read what the note touches: the files the tasks and links name, the latest session log entry, and the vault note, if it links one. Most of those are archived: the board is the only home for projects, and the obsidian-gtd skill says what stays in the vault.
3. Do what each note asks:
   - **Tasks**: create, edit, finish or archive them with `backlog`. A title is one concrete action; the description says why and where to start, naming files and devices. Archive or finish the tasks the note settles, in any project. When nothing follows from what you know, add no task rather than make one up: the board then marks the card as having none ready, which prompts Jonas better than a placeholder does.
   - **The card**: `project-board set <id>` with `--status`, `--stands`, `--summary`, `--tag` or `--link`. A project moving to done (finished, nothing left) or dropped (abandoned or superseded) has no open tasks left behind.
   - **The project's documents**: edit the file where the information belongs (README, HANDOFF), in its voice and structure.
   - **Work beyond that** (code, a print, a purchase, a message to someone) waits for a session of its own: write it down as a task, and say so in the answer. Do it in this pass only when the note asks for it now, and then as any task in that project, following its CLAUDE.md.
   - Turn a note's relative dates ("next week", "on Friday"), counted from when it was written, into absolute ones, and a real deadline into `--due-date`.
   - A note with replies is a conversation. Read it in order; the latest reply from Jonas ("You") is what to act on.
4. Answer each note once it is dealt with, from the folder `notes` names:
   - Done: `backlog task edit <ID> -s Done --final-summary "<what changed>"`, one or two sentences naming what changed and where.
   - Won't do (already done, the wrong project, it conflicts with something): the same, with the reason as the summary.
   - Ambiguous, or a decision only Jonas can make: `backlog task ask <ID> "<question>" --author @claude`. It stays open and shows as "Claude asked". Ask it in the final message too.
   Finish only what was acted on.

   An answered task: read the whole task, then do what the answer settles, within the limits of step 3. Take it off the queue with `backlog task edit <ID> --comment "<what came of the answer>" --comment-author @claude`, or finish the task if nothing is left of it.
5. Commit `backlog/` and any documents the way the project's CLAUDE.md says. With no guidance, commit `backlog/` alone and leave other changes uncommitted and listed. Never commit it in a public repo or someone else's (`git check-ignore backlog` tells). mtg has agents landing work on main: commit only your own paths there.
6. Note decisions in each project's session log (`cd <project> && llm-log note decision "…"`), as the llm-sessions rule says.
7. End with one line per note or answered task, grouped by project: what was done, or the question asked back.

The board in a browser picks the answers up on Refresh, or by itself when its tab comes back after two minutes away. Jonas reads them in the drawer, then clears them (the task stays, done, without its label) or replies, which puts the note back in the queue. `project-board note <project> "<text>"` queues one from a terminal.

`project-board questions` lists every unanswered question on any task, for "what do you need from me".
