# Landing previews

The start page shows screenshots of the real app, labelled as previews (issue #157). This page
says how they are made.

## Command

```sh
task landing:previews
```

- It builds `web/` into `web/dist`.
- It fetches the headless Chromium shell with the `playwright` CLI that `mise.toml` pins.
- It runs `landing/scripts/previews.ts`.
- It writes the images to `landing/src/assets/previews/`. They are committed.

## How it renders

- A local static server serves `web/dist`. No API and no database run.
- The script answers every `/api/v1` request itself from `landing/scripts/previews/fixtures.ts`.
  A request without a fixture fails the run.
- The page clock is fixed to 20 November 2026, the time zone is Europe/Berlin, animations are off.
- Each view is rendered in German and English, light and dark.
- The PNG screenshot is encoded by sharp with fixed WebP settings.

The same web build, the same browser build and the same operating system give the same bytes.
A different operating system may render fonts differently, so regenerate on one machine.

## Views

- The list and its order are `PREVIEW_VIEWS` in `landing/src/previews.ts`.
- Only views that exist in `web/src/views` are listed. A new view needs its fixtures and its two
  texts in `landing/src/locales/{de,en}.json` under `previews.items`, in the same order.
- Today: documents, one invoice, customers and the EÜR report. The home view is left out until it
  shows more than a placeholder text.

## Fixture data

- Everything is invented: names of fictitious companies, `example.test` addresses, made up amounts.
- No real customer data and no real names enter a fixture.
- The EÜR fixture marks its mapping as verified so the image shows no warning on every line. The
  real 2026 mapping is unverified. The fixture is not evidence of anything.

## Size and format

- WebP, 1200 by 750 pixels, set as `width` and `height` on every image.
- Budget: 80 KiB per image, `PREVIEW_MAX_BYTES`. The script fails above it, and
  `landing/src/previews.test.ts` checks the committed files.
- Sixteen images in total: four views, two languages, two colour modes.

## Label

- Each image carries a `GovueBadge` with `Vorschau` or `Preview` in the markup, not in the pixels.
- Each alt text says preview. `landing/src/previews.test.ts` fails otherwise.
- The page picks the light or dark image by the pinned colour mode, else by the system.
