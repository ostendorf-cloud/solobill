<div align="center">

<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/wordmark-dark.svg">
    <img src=".github/assets/wordmark.svg" alt="Solobill" height="48">
  </picture>
</h1>

**Invoicing for sole traders in Germany that you run yourself**

[![License](https://img.shields.io/badge/license-Elastic--2.0-00656e?style=flat-square&labelColor=24292f)](LICENSE)
[![CI](https://img.shields.io/github/actions/workflow/status/ostendorf-cloud/solobill/check.yaml?label=CI&style=flat-square&labelColor=24292f)](https://github.com/ostendorf-cloud/solobill/actions/workflows/check.yaml)
[![Scorecard](https://img.shields.io/ossf-scorecard/github.com/ostendorf-cloud/solobill?label=scorecard&style=flat-square&labelColor=24292f&color=00656e)](https://scorecard.dev/viewer/?uri=github.com/ostendorf-cloud/solobill)

**[📚 Documentation](docs/index.md)** · **[🤝 Contributing](CONTRIBUTING.md)** · **[🔒 Security](SECURITY.md)**

</div>

---

## ✨ What it is

Solobill writes invoices for a sole trader in Germany, on your own server. You keep your customers, write a draft and issue it. The issued invoice gets a number without gaps and a PDF that stays the same, also when your address or the customer changes later. You write quotes and turn them into invoices, give discounts, and correct or cancel an invoice with a new document. You record payments and other income and see what is open. You send e-invoices as ZUGFeRD and XRechnung and read the ones you receive. You upload receipts, which are locked in your own store, and book your expenses. It handles small businesses under section 19 UStG and standard VAT, in German and English.

A hosted invoicing service needs no server of your own and offers more, such as tax reports and a bank connection without a setup of your own. Solobill fits when you want your invoices to stay with you. It reads the file that you export from your bank, or connects to it through Enable Banking with your own access, and suggests which invoice each amount pays.

Read about the [limits of Solobill and what a tax advisor must check](docs/03.concepts/2.what-a-tax-advisor-must-check.md).

## 🚀 Quick start

You need Git and either Docker or Podman with Compose. Use this setup only on your own machine. The sign-in stub lets you in without a password.

```sh
git clone https://github.com/ostendorf-cloud/solobill
cd solobill
docker compose --profile app up --build --detach
```

For Podman, replace `docker compose` with `podman compose` and use a Compose provider that supports profiles and dependency conditions.

Open `http://localhost:3000` and sign in with "Example ID".

Run `docker compose --profile app down` to stop the services and keep your data.

Adding `--volumes` deletes the local data.

On Kubernetes, [install Solobill with Helm](docs/01.getting-started/2.install-with-helm.md) from the published chart and images.

## 📚 Documentation

The [documentation](docs/index.md) covers setup, settings and operation, also [in German](docs/de/index.md).

Owners can [give a program an API token](docs/02.guides/19.use-an-api-token.md) to read, create drafts or perform all member actions for one business. Staff review the discount reasons and issue the quote in Solobill.

Upgrade every API replica before creating tokens or enabling handovers. Older replicas refuse the new scopes. Earlier versions cannot read frozen version 4 quotes. A schema rollback preserves request keys and reasons privately. Stop writes before rollback and restore this version before serving those quotes again.

## 🛠️ Development

See [CONTRIBUTING.md](CONTRIBUTING.md) for development tools and checks.

## 📄 License

Solobill is source available under the [Elastic License 2.0](LICENSE).
