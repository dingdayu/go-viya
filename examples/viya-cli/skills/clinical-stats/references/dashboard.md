# Dashboard plan and template workflow

`reports` creates Visual Analytics reports. It does not generate ODS TLF files;
those come from SAS programs and are collected as execution artifacts.

## Spec (version 1)

```yaml
version: 1
templateReportId: 2f0c7c1e-0000-0000-0000-000000000000
targetFolder: /folders/folders/@myFolder
name: ADAE Overview - QC
dataSource:
  server: cas-shared-default
  library: Public
  table: ADAE_SUMMARY
parameters:
  P_VALUE: "0.05"
```

From-scratch mode is deliberately small. Supported object types are
`barChart`, `pieChart`, and `listTable`; anything else is rejected as outside
the verified capability boundary. Pages may be declared with `pages`; objects
may reference a page label and data roles.

## Plan first

```bash
viya-cli reports plan --file dashboard.yaml -o json
```

`plan` parses, validates, and prints the resolved mode, target folder, data
source, parameters, page/object plan, and write list. It performs no HTTP
requests and writes nothing.

## Create

```bash
viya-cli reports create --file dashboard.yaml -o json
```

Template mode:

1. Copy the template with `resultNameConflict=abort`.
2. Apply `updateData` and `setParameterValue` only to the new report.
3. Read the new report content back and verify the requested table and parameter
   names.
4. Report `verified`, `verification`, and `previewStatus`.

If the copy conflicts with an existing name, create fails; it never overwrites.
If the new content still points at the template data source, or a parameter
cannot be observed, create fails rather than claiming the dashboard is usable.
No step modifies the template.

## Preview

```bash
viya-cli reports preview --id <id> --format png --out ./preview/dashboard.png
viya-cli reports preview --id <id> --format png --object "AE Table" --out ./preview/table.png
```

Requested object scope is passed to the export. A failed render fails the
command; it does not fall back to the whole report. Filters are rejected because
the API path used here cannot apply them. PDF export may be asynchronous on some
deployments; an async response is reported as a pending/unsupported capability,
not as a downloaded file.

## Human confirmation

Before `create`, show the user:

- template report ID and last modified/version, when available;
- replacement data source, metric denominator, and applicable filters;
- target folder and new report name;
- parameters and expected changes;
- that the template is copied, not edited.

After `create`, return the new report ID, actual binding, verification status,
and the preview file path. Confirm the dashboard is an operational/QC product,
separate from formal TLF delivery.
