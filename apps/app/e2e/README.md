# Web tests and preview

The tests run the built web app against a mock API in `mock-api.ts`. `task check:web-e2e` builds and runs them.

## Look at the pages

```sh
task setup
task preview:web
```

`task setup` is needed once. `task preview:web` builds the web app, starts the mock API with invented data and prints an address for every page in German and English, signed in. Among them are the overview, the list of invoices, an invoice opened beside the list, the bank transaction that pays an invoice, and the chooser of businesses. No API, database or container engine is needed. Press Ctrl+C to stop it.

- The app listens on `http://127.0.0.1:3300` and the mock API on the port after it. `task preview:web -- --port 4300` changes both.
- The data and the clock of the browser stand on 31 December 2026, so a page looks the same on every day. `--today 2026-11-15` takes another day.
- A reload in the browser keeps what you changed. To start again from the same data, send `curl -X POST http://127.0.0.1:3301/__mock/demo`.
- A change of the code needs a new start, which builds again. For work with reload use `task dev` and `task dev:web`.

## Review expense entry

Open the addresses printed by `task preview:web`. The `expenses` route lists unbooked receipts. Use `expense-plain` for a PDF, `expense-xml` for a readable invoice and `expense-match` for the software receipt. Enter December 28, 2026 as the payment date to see the €89 debit. Choose a category, assign the debit and book the expense. Open the first line in Expenses to check the saved details. The mock download is a placeholder. The HTTP tests check the CSV files in a real export.

## Look at the draft pages

The links of `task preview:web` include every state of the page on which a document is written. With the default port and data they are:

| Page                                       | Address after `http://127.0.0.1:3300/de-DE/businesses/0199f3a2-7c10-7b3e-9d52-000000004078` |
| ------------------------------------------ | ------------------------------------------------------------------------------------------- |
| New invoice                                | `/invoices/new`                                                                             |
| Saved invoice                              | `/invoices/0199f3a2-7c10-7b3e-9d52-000000004088`                                            |
| The same, tab "Preview" of a narrow window | `/invoices/0199f3a2-7c10-7b3e-9d52-000000004088?view=preview`                               |
| Correction                                 | `/invoices/0199f3a2-7c10-7b3e-9d52-000000004108`                                            |
| Cancellation                               | `/invoices/0199f3a2-7c10-7b3e-9d52-000000004109`                                            |
| New quote                                  | `/quotes/new`                                                                               |
| Saved quote                                | `/quotes/0199f3a2-7c10-7b3e-9d52-000000004107`                                              |

The PDF in the preview is a file from `samples/`, printed by the template of the server. The mock API has no renderer, so the page does not change while you type. Use `task dev` and `task dev:web` to see that. After a change of the template, print the files again:

```sh
go run ./internal/pdf/samples apps/app/e2e/samples
```

## Save pages as HTML

```sh
pnpm --dir apps/app exec playwright install chromium
task preview:web -- --save /tmp/solobill-pages
```

The first line is needed once. The command writes each page in both languages as one HTML file with its styles inside, and ends. It needs no test and no running preview. The files open in every browser without a server. They have no scripts, so their links and buttons do nothing. The PDF of a preview is in them as a picture.

To save a single page by hand, start the preview and open its address, then use "Save page as" of the browser.

## Take pictures

`screenshot.ts` takes the pictures of the landing page. The head of the file says how to run it.
