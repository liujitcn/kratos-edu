<!-- prettier-ignore -->
# @manager/admin-module

The Manager business module for the admin app in `admin`. APIs, RPCs, pages, and business components are maintained together in this package, which can be composed into different hosts locally.

The 30 education pages cover the teaching desk, class management, curriculum, question banks, homework, grading, exams and reports. See the [service map](../../../../../docs/Proto服务设计.md) for the 25 admin services and the app services used for student mode. Each service belongs to one table within its endpoint package. Run `make -C frontend ts` at the repository root to regenerate the TypeScript contracts and request adapters.

The host extends the notification resolver shared by the bell and inbox in kratos-admin 0.1.50. Only `EDU_DETAIL` actions for answer attempts and classroom applications have teacher routes. Both routes reload the authorized record. Verify these two actions when upgrading the system package.

## Files and directories

```text
packages/modules/manager
├── src
│   ├── api                       # Request files follow the complete Proto path and service file name
│   ├── rpc
│   │   └── README.md             # Proto-generated directory notes
│   ├── components                # Optional components shared inside this module
│   ├── views
│   │   ├── index/index.vue
│   │   └── subject/catalog/index.vue
│   ├── index.ts
│   └── module.ts
├── package.json
├── README.md
├── tsconfig.json
└── tsconfig.package.json
```

| Path | Purpose |
| --- | --- |
| `src/index.ts` | npm entry point exporting `managerAdminModule`. |
| `src/module.ts` | Collects `src/views/**/*.vue` and declares the `manager` module. |
| `src/api/<proto-path>/*.ts` | Request wrappers matching the full Proto path and service filename. |
| `src/rpc/README.md` | Describes this module's RPC generation directory and public package subpath. |
| `src/views/index/index.vue` | Starter page included in the template. |
| `src/views/subject/catalog/index.vue` | Subjects and grades under Teaching content. The shared catalog uses separate write permissions for subjects and grades. |
| `package.json` | Declares dependencies, module entry, API/RPC subpaths. |
| `README.md` | Documents this business module's files and integration workflow. |
| `tsconfig.json` | Development-time type-check configuration. |
| `tsconfig.package.json` | Generates declaration files for local packaging. |

## Development guidelines

- Place APIs under `src/api/<proto-path>` to match the complete Proto path, for example `src/api/base/v1` and `src/api/system/admin/v1`. Keep filenames aligned with service filenames. Preserve full RPC paths under `src/rpc/<proto-domain>/<version>`; do not flatten them.
- Put pages under `src/views`. Keep page-specific components next to the page; create `src/components` only when multiple pages in this module share a component.
- Import core capabilities through public subpaths of `@liujitcn/kratos-admin-core`; do not depend on core source directories.
- Use Vue Router for navigation between modules. Cross-module code reuse requires an explicit public npm export from the other module.
- Prefix dynamic menu component paths with `manager/`. The starter page path is `manager/index/index`; `index/index` is not supported.
- Replace core static pages only by explicitly mapping them in `staticViews` using the `ADMIN_STATIC_VIEWS` export from core.

The module runtime interface is `managerAdminModule`, exported from `src/index.ts`. APIs and RPCs are public through `package.json#exports`; pages are registered only through `AdminModule.views` and are not exported as npm subpaths. Add explicit component exports only for genuine cross-module reuse. Files under `src` do not become public automatically.

Host integration:

```ts
export const adminModuleManifest = [
  {
    packageName: "@manager/admin-module",
    load: async () => (await import("@manager/admin-module")).managerAdminModule
  }
];
```

## Commands

```bash
pnpm --filter @manager/admin-module type:check
pnpm --filter @manager/admin-module build:package
pnpm --filter @manager/admin-module pack
```
