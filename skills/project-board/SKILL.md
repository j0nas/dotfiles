---
name: project-board
description: Process the comments Jonas queued on his project board's cards (project-board, the kanban over ~/Desktop/projects): act on each one, update the card and the project's documents, and answer it. Triggers on "process the board", "process the dashboard", "go through my board comments", "what's queued on the board".
---

# Processing the project board

The board (`project-board`, alias `board`) is a kanban over `~/Desktop/projects/<category>/<name>`. Each card is an entry in `~/Desktop/projects/projects.json`; `project-board --help` has the commands. From a card's drawer, under "Comments for Claude", Jonas leaves comments that wait as open until he asks for a pass over them. Each is a request about that project: a correction to the card, something to write down in its documents, a change of status, a question. The flow follows Touchup's: queued, acted on, answered, and the answer shows on the card.

## The routine

1. `project-board comments` lists the queue: open comments by project, each with its six-character id and the replies so far. An empty queue: say so and stop. `--json` adds each project's path.
2. For each project in the queue, `project-board show <project id>` (such as `code/touchup`; a comment id won't do) prints the card, its comments and its scanned facts (docs, git, session log, vault note). Then read what the comments touch: the files named in the card's links and docs (HANDOFF.md, README.md, CLAUDE.md, a TODO), the latest session log entry, and the vault note in Jonas' vault in iCloud, which the obsidian-gtd skill describes.
3. Do what each comment asks:
   - **The card**: `project-board set <id>` with `--status`, `--next`, `--left-off`, `--blocked-on`, `--summary`, `--add-loop`/`--drop-loop` or `--tag`. The session-end rules for cards hold: next is one concrete action, left_off names files and devices, and both stay under the limits `set` warns about. Drop the open loops the comment settles, on any card; one moving to done (finished, nothing left) or dropped (abandoned or superseded) also gets an empty next (`--next ""`). When nothing follows from what you know, leave next empty rather than make one up: the board then marks the card as having no next step, which prompts Jonas better than a placeholder does.
   - **The project's documents**: edit the file where the information belongs (HANDOFF, README, TODO, the vault note's tasks), in that file's voice and structure. A project that ends also settles the open items its docs list (a build-notes or TODO section).
   - **Work beyond the documents** (code, a print, a purchase, a message to someone) waits for a session of its own: write it down as the card's next step or an open loop, and say so in the answer. Do it in this pass only when the comment asks for it now, and then as any task in that project, following its CLAUDE.md.
   - Comments are dated (`created`); turn their relative dates ("next week", "on Friday") into absolute ones before they go on the card or in a doc, which are read weeks later.
   - A comment with replies is a conversation. Read it in order; the latest reply from Jonas ("You") is what to act on.
4. Answer each comment once it is dealt with:
   - `project-board resolve <comment> "<what changed>"`: one or two sentences naming what changed and where (card fields, files).
   - `project-board dismiss <comment> "<why>"`: already done, the wrong project, or it conflicts with something; say which.
   - `project-board reply <comment> "<question>"`: it is ambiguous, or needs a decision only Jonas can make. It stays open and shows as "Claude asked" on the card. Ask it in the final message too.
   Resolve only what was acted on. A comment id can be shortened to its first 3+ characters.
5. Changes in a project's git repo are committed the way its CLAUDE.md or AGENTS.md says; with no guidance there, leave them uncommitted and list them. `projects.json` is in no repo.
6. Note decisions in each project's session log (`cd <project> && llm-log note decision "…"`), as the llm-sessions rule says.
7. End with one line per comment, grouped by project: what was done, or the question asked back.

The board in a browser picks the answers up on Refresh, or by itself when its tab comes back after two minutes away. Jonas reads them in the drawer, then clears them, or replies, which puts the comment back in the queue. A comment can also be queued from a terminal: `project-board comment <id> "<text>"`.
