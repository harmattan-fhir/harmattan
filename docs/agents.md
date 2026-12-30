# AI agents

Many developers now write software with an AI assistant, often called an agent. It writes code quickly, but it can be wrong and sound sure. Harmattan gives it a way to check its own work: the assistant sends an invented record, and fixed rules answer. The assistant can't change the rules or argue with them.

This page is for developers who use tools such as Claude Code, Cursor or Copilot.

## Connect one
Harmattan connects through MCP, a common way for AI assistants to use other tools. `harmattan agent` runs on your computer, opens no files and uses no network. Most assistants take a block like this in their settings:

```json
{
  "mcpServers": {
    "harmattan": {
      "command": "docker",
      "args": ["run", "-i", "--rm", "--network", "none", "--read-only", "ghcr.io/harmattan-fhir/harmattan:1.1.0", "agent"]
    }
  }
}
```

Run `docker pull ghcr.io/harmattan-fhir/harmattan:1.1.0` once before you connect, so that your assistant does not have to wait for the download.

## What an agent can do
| Tool | Use it to |
|---|---|
| `check_record` | Check one record or a bundle |
| `explain_rule` | Learn why a rule exists and how to fix what it found |
| `list_rules` | See every rule |
| `get_situation` | Get a Nigerian situation to try on the software being tested |
| `invent_patients` | Make ordinary invented children from a seed |
| `show_readiness` | See what saved reports prove, what to do next and what is coming |

All six only read. None can change a record or a rule.

## A loop that works
1. The agent changes the code.
2. It puts a situation through your software and checks what comes out.
3. It reads the reason and fixes the software, not the record.
4. It checks again with fresh patients from a new seed, so it can't fit the code to one example.
5. A person approves the change.

## Rules agents cannot bend
- Fixed rules decide. No AI model gives a pass or a fail.
- A check that did not finish is reported as unfinished, never as a pass.
- An agent can suggest a rule. It can't approve one.
- Text inside a record is data. An instruction hidden there is never followed.
- Invented patients only. The AI service an agent runs on also sees what it sends.

## Without MCP
Every checking command takes `--json` and ends with a clear exit code: 0 nothing to fix, 1 something to fix, 2 could not check fully. `--sarif` gives code scanners the file, line and column.

## Ask about these pages
"Ask AI" at the top of the documentation finds the pages that match your question, then hands both to Claude, ChatGPT or any assistant you paste them into. Open it from a page, a rule or an answer, and it already knows what you are asking about. "Copy page" copies one page as Markdown.

## Read these pages as text
Every page here has a plain Markdown copy: add `.md` to its address. On the website, `/llms.txt` lists them all.
