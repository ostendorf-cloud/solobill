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

## Save pages as HTML

```sh
pnpm --dir apps/app exec playwright install chromium
task preview:web -- --save /tmp/solobill-pages
```

The first line is needed once. The command writes each page in both languages as one HTML file with its styles inside, and ends. It needs no test and no running preview. The files open in every browser without a server. They have no scripts, so their links and buttons do nothing.

To save a single page by hand, start the preview and open its address, then use "Save page as" of the browser. On the command line, `chromium --headless --virtual-time-budget=10000 --dump-dom <address>` prints the rendered page.

## Take pictures

`screenshot.ts` takes the pictures of the landing page. The head of the file says how to run it.
