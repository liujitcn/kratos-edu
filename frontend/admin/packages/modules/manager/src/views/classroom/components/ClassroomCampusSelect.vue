<template>
  <TenantProjectSelect
    :model-value="selection"
    :options="options"
    :placeholder="label"
    :aria-label="label"
    @update:model-value="selectScope"
  />
</template>

<script setup lang="ts">
import { computed } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import { useTenantScope } from "@liujitcn/kratos-admin-core/tenant";
import TenantProjectSelect, { type TenantProjectSelection } from "@liujitcn/kratos-admin-system/components/tenant-project/TenantProjectSelect.vue";
import type { TreeBaseTenantProjectResponse_Option } from "@liujitcn/kratos-admin-system/rpc/system/admin/v1/base_tenant_project";
import type { ClassroomCampus } from "@manager/admin-module/rpc/manager/admin/v1/classroom_info";

const props = defineProps<{ campuses: ClassroomCampus[] }>();
const scope = defineModel<string>();
const { isDefaultTenant, currentTenantId, resolveTenantLabel } = useTenantScope();
const label = computed(() =>
  isDefaultTenant.value ? `${t("manager.classroom.school")} / ${t("manager.classroom.campus")}` : t("manager.classroom.campus")
);
const selection = computed(() => (scope.value ? { value: scope.value } : undefined));
const options = computed<TreeBaseTenantProjectResponse_Option[]>(() => {
  const tenantId = currentTenantId.value ?? 0;
  const campuses = props.campuses.map(campus => ({
    value: `project:${tenantId}:${campus.id}`,
    label: campus.name,
    type: "project",
    tenant_id: tenantId,
    project_id: Number(campus.id),
    disabled: false,
    children: []
  }));
  if (!isDefaultTenant.value || !tenantId) return campuses;
  return [{
    value: `tenant:${tenantId}`,
    label: resolveTenantLabel({ tenant_id: tenantId }) || t("manager.classroom.school"),
    type: "tenant",
    tenant_id: tenantId,
    project_id: 0,
    disabled: false,
    children: campuses
  }];
});

/** 保留节点键中的原始校区编号，避免数字转换丢失精度。 */
function selectScope(selection?: TenantProjectSelection) {
  scope.value = selection?.value;
}
</script>
