# Infra multi-tenancy tests

The private E2E runner supplies the profile and its setup and teardown files.
The legacy folder and profile names are required for [private CI compatibility](../../../../../../README.md#compatibility-with-private-ci).

From the E2E package directory with the profile installed, list the suite or run one file.

```bash
npx playwright test --config=playwright-config/phoenix-playwright.config.ts --list
npx playwright test --config=playwright-config/phoenix-playwright.config.ts tenant.test.ts
```
