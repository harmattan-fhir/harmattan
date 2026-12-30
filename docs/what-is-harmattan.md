# What is Harmattan?

Harmattan is a free, open source tool that checks health records for mistakes. It is built for Nigeria, and for the people who make, buy and use health software there.

When a patient moves from one clinic to another, their record should move too. For that to work, health software shares records in one agreed format, called FHIR (said "fire"). Harmattan checks that a record follows that format. Then it checks something a format can't tell you: whether the record makes sense for a real patient in Nigeria.

For every mistake, it shows where it is, why it matters and how to fix it.

## An example
A record says a child was born on 1 February and had a vaccine on 15 January. Every date is written correctly, so software can easily accept it. But nobody is vaccinated before they are born. One of the two dates is wrong, and the child may miss a dose because of it.

Harmattan finds that. It also knows what is unusual but true. Many Nigerian babies are vaccinated before their naming day, so a baby with no name is accepted, with a reminder to add the name later.

## What you can do with it
| You would like to | What Harmattan gives you |
|---|---|
| Check a record, or a register in Excel | [The checker](start.md), a page in your browser |
| See it working before you connect anything | [The demo clinic](demo-clinic.md), a pretend clinic with invented patients |
| Find mistakes each time your software changes | [A check on every code change](../deploy/README.md) |
| Know what your software does when the network fails | [A practice exchange](practice-server.md) that breaks on purpose |
| Prepare for certification | [A readiness report](readiness.md) on what you can already show |
| Work on this as a team | [A shared page](shared.md) with sign-in and history |

## Who it is for
- **Health workers and records officers.** You know what really happens in a clinic. [Learn what the answers mean](answers.md), or [tell us about a situation](https://github.com/harmattan-fhir/harmattan/issues/new?template=1-situation.yml) that software gets wrong. You don't need to write code.
- **People who make health software.** Find mistakes on your own computer, before a clinic does. [Run your first check](start.md).
- **Programmes, states and buyers.** Ask suppliers to show how their software handles Nigerian records, and [add your own rules](rule-packs.md).
- **Students and teachers.** [Eight short exercises](exercises/README.md) teach FHIR with Nigerian examples.

## What it does not do
- It does not certify software. An answer is a practice check, not a government certificate.
- It does not change a record. It tells a person what to fix.
- It does not decide care. It never comments on a diagnosis, a dose or a treatment.
- It does not send the records you check to anyone else. The check runs on your own computer or your team's server. Only the test tools send records on, to a test system that you name.

Use invented patients for all testing. Harmattan can make them for you.

## Words we use
| Word | What it means |
|---|---|
| **FHIR** | The format that health software around the world uses to share records. Harmattan reads release 4, written R4 |
| **Record** | One piece of health information, such as a patient's details, a vaccine dose or a claim |
| **Rule** | One thing Harmattan looks for, with a reason and a source. Each has a code, such as NG-VAX-004 |
| **Profile, guide** | Extra requirements that a country or programme adds to FHIR. Nigeria's are drafts |
| **Exchange** | The shared system that clinics send records to, so that other clinics can find them |
| **Test system** | A copy of your software used only for trying things, with no real patients in it |
| **LGA** | Local government area |
| **Terminal** | The window where you type commands. It is called PowerShell on Windows |
| **Pipeline, CI** | Checks that run by themselves each time a developer changes the software |
| **Server, address** | A computer that answers other computers, and the link you reach it by |

## Next step
[Run your first check](start.md). It takes a few minutes and needs no account.
