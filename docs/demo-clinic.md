# Demo clinic

The demo clinic is the easiest way to understand Harmattan. It is a pretend clinic, with a computer system like the ones real clinics use. You can watch it work and break it safely, because every patient is invented.

The clinic registers a patient and asks Harmattan whether the record is right. Good records go on to a pretend national exchange, the shared system where other clinics would find them. Records with a mistake are held back for staff to correct.

It comes with Harmattan, so there is nothing more to install.

## Open it
```bash
harmattan demo
```
Then open http://localhost:4880/clinic/ in your browser. The installer also offers to open it for you, and the checker links to it at the top of every page.

With Docker:
```bash
docker run --rm -p 127.0.0.1:4880:4880 ghcr.io/harmattan-fhir/harmattan:1.1.0 demo --in-container
```
Would you rather install nothing? [Open it in GitHub Codespaces](https://codespaces.new/harmattan-fhir/harmattan?quickstart=1). It runs on the free hours of your own GitHub account, so delete it when you are done.

## Watch a day go by
Press **Play** and patients start to arrive. Each one is a line in the clinic log: when they came, who they are, what happened, Harmattan's answer and where the record went. Most records are good, some have a flag, and a few have mistakes that the clinic holds back. Click a line to see the record.

Now open the **Exchange** and watch the records arrive. Switch the exchange off, as happens on a bad network day, and the clinic keeps its records until it is back. It keeps up to 500, then takes no new ones.

Press **Pause** at any time. Nothing from the day arrives after that. The day also stops a minute after you close or hide the page, or when the exchange is full, after about 50 minutes. **Clear** empties it. Without Play, nothing happens until you do it yourself.

## Three pages, three jobs
| Page | The question it answers | What you do there |
|---|---|---|
| **Check** | Is this record right? | Paste or open your own data, or choose an example. See the line, the reason and the fix |
| **Demo clinic** | What does software that uses Harmattan do all day? | Press **Play**, choose one of 17 scenarios, invent up to 50 patients, or switch on a bug real software has |
| **Exchange** | Does my software cope when the exchange fails? | Take the exchange down, slow it or lose its answers, while the clinic or your own app sends to it |

Green was accepted, amber was accepted with a flag, and red was rejected and held for staff. [What the answers mean](answers.md)

## Check the results
You can also run everything at once, without the page:
```bash
harmattan demo --check
```
This plays the 17 scenarios, 6 software bugs, 5 bad days at the exchange, all 46 situations and 30 invented patients. What must happen is written down before the run, so any surprise is a failure, and the command then ends with 1. In our run, all 104 went as expected. `harmattan demo --check --json` prints the same results on your own machine.

It shows that Harmattan and this clinic work together on invented data. It doesn't show how your own system does. For that, [put Harmattan to work](../deploy/README.md).

## Connect your own system
When you have seen the demo, put your own test system in its place. You can replace the clinic with your app, or the exchange with your server. Either way, the exchange's traffic log shows every message, under **Your own app** or **The demo clinic**. Use a test system, never a live one.

| You have | Do this |
|---|---|
| **An app that sends records** | Start `harmattan demo`. In your app's test settings, put `http://localhost:4880/exchange/fhir` where the real exchange's address goes. Use your app as usual, then break the exchange and see what your app does. |
| **A server that receives records** | Run `harmattan demo --in-front-of http://localhost:8080/fhir --test-system`, with your server's address. Press **Play**, and the clinic's patients go through the exchange to your server. Its answers come back into the log, and you can still break the line between them. |

The patients the clinic sends stay on your server until you remove them, and a server that asks for its own sign-in refuses the clinic. If your app runs on another device or in a container, use the [practice server](practice-server.md) with `--listen 0.0.0.0:4895` instead.

Turn on **Sign-in** and the exchange answers 401 until a request carries a token. The clinic then signs in by itself. For your own app, the page shows the token address and the practice client. [How sign-in works](practice-server.md).

## Use it in your own work
- **Research:** `harmattan demo --check --json` prints the results with the version and the rules they came from, so others can repeat them. To cite Harmattan, use [`CITATION.cff`](https://github.com/harmattan-fhir/harmattan/blob/main/CITATION.cff).
- **Your own app:** [`internal/clinic`](https://github.com/harmattan-fhir/harmattan/tree/main/internal/clinic) is a short example of calling Harmattan and an exchange over HTTP, keeping a visit when either is down, and sending it again in a way that keeps one copy.
- **A new scenario:** add one entry to `scenarios.go` there. It then appears on the page and in the run.

## What it does to your computer
- It answers on your own computer only, and sends nothing to the internet. With `--in-front-of`, it sends the clinic's invented records to the test system you name, wherever that is.
- It starts when you first open it, keeps everything in memory, and forgets it all when you press Ctrl+C.
- A [team page](shared.md) never has it, so invented records stay away from real work.

Never type a real patient into it.

The demo clinic shows Harmattan at work. To test your own FHIR server on a clinic's bad days, use the [clinic simulator](clinic-simulator.md).
