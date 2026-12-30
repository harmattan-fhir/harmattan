# File types

Health records live in many kinds of files, from the FHIR files that software sends to the Excel register on a clinic's computer. Harmattan reads both. This page shows which files work and how to lay out a register.

| File | What Harmattan does |
|---|---|
| FHIR in JSON (`.json`, `.ndjson`), the most common way software sends records | Checks it as it is |
| FHIR in XML (`.xml`), the other common way | Reads it, then checks it. In a terminal, problems point to the line in your XML. The checker shows the record as JSON, and points to the line there |
| Excel and CSV registers (`.xlsx`, `.csv`, `.tsv`) | Reads a list of patients or vaccine doses, turns each person's rows into a FHIR record, then checks them. Problems point to the row |

In the checker, choose **Open a file**, drop a file on the page, or paste rows straight from Excel. In a terminal:
```bash
harmattan check register.csv
```

## Registers
A register is a list of patients, or of the vaccines they were given. Give each person or dose its own row, and put headings above the columns. This is a whole register:
```csv
Card No,Surname,First name,Date of birth,Sex,State,LGA,Phone,Vaccine,Date given,Batch,Expiry
C-0412,Okafor,Adaeze,01/02/2026,F,Enugu,Aninri,08000000101,Penta 1,15/03/2026,INVENTED-1,31/12/2027
C-0413,Bello,Musa,03/02/2026,M,Kaduna,Aninri,08000000102,BCG,04/02/2026,INVENTED-2,31/12/2027
```
The second row is refused: Aninri is in Enugu, not Kaduna.

| About | Headings it knows, among others |
|---|---|
| The person | Card No, Name, Surname, First name, Middle name, Date of birth, Sex, NIN, Phone |
| Where they live | State, LGA, Ward, Address, Village |
| One dose in each row | Vaccine, Dose, Date given, Batch, Expiry |
| One column for each vaccine, with the date in it | BCG, OPV 0, Penta 1, PCV 1, Rota 1, IPV 1, MR 1, Yellow fever and the others |

- Titles above the headings are fine. A sheet with two different tables is refused, so nobody in one of them is missed. In Excel, the first sheet with headings it knows is read.
- Dates are read with the day first, as Nigeria writes them. If other dates in the file only fit the month first, a note says so. Excel's own dates are read exactly.
- A time of day beside a date is left out, and a note says so.
- Rows are joined as one person only when the card number, national ID, or full name and birth date match, and so does everything else about them.
- A word such as Nil or Null in a name is kept, because it can be a name, and a note says so. Leave the cell blank if there is none.
- Any column it can't read is named, so you know what was not checked.
- Nothing is corrected. A date or number that makes no sense stays as it was typed, so the check finds it.

This finds mistakes in the parts of the register that Harmattan can read. It doesn't test the software that will send those records. For that, check the FHIR your software makes.

## Files it can't read
| File | What to do |
|---|---|
| HL7 version 2, CDA | Turn it into FHIR with your integration engine, then check what comes out. That conversion is where mistakes happen |
| PDF, photo or scan | Export the data from the software that made it, or type it into a register |
| Older Excel (`.xls`), or one with a password | Save it as `.xlsx` or CSV |
| FHIR in Turtle | Save it as JSON or XML |
| CSV with a quote mark that never closes | Close it on the line Harmattan names. Left open, it would hide the people on the rows after it |
| Excel with a formula that has no saved answer | Open it in Excel and save it again. Files made by other programs often need this |

Two limits in XML: Harmattan doesn't check the order of the elements, and it refuses a file with a document type, as FHIR does.

A register can have 200,000 people, and a cell 32,767 characters, as in Excel.

Files are read on your own computer, up to 20 MB each. FHIR takes more room than a register, so the checker may ask you to split a large one; `harmattan check` reads it whole. Use invented patients only.
