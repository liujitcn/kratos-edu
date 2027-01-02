<template>
  <div v-if="option.series[0].data.length" class="report-donut">
    <ECharts :option="option" height="184" aria-hidden="true" />
    <div class="report-donut-caption">
      <strong>{{ summary }}</strong>
      <el-text tag="small">{{ caption }}</el-text>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from "vue";
import ECharts from "@liujitcn/kratos-admin-core/components/ECharts/index.vue";

const props = defineProps<{
  values: { name: string; value: number }[];
  colors: string[];
  summary: string | number;
  caption: string;
}>();

// 使用与图例一致的颜色，零样本和未估时的数据只出现在文字明细中。
const option = computed(() => ({
  animation: false,
  tooltip: { trigger: "item" as const, valueFormatter: (value: unknown) => Number(Number(value).toFixed(2)).toString() },
  series: [
    {
      type: "pie" as const,
      radius: ["60%", "83%"] as [string, string],
      label: { show: false },
      data: props.values.flatMap(({ name, value }, i) =>
        value > 0 ? [{ name, value, itemStyle: { color: props.colors[i % props.colors.length] } }] : []
      )
    }
  ]
}));
</script>

<style scoped lang="scss">
.report-donut {
  position: relative;
}
.report-donut-caption {
  position: absolute;
  inset: 0;
  display: grid;
  align-content: center;
  justify-items: center;
  gap: 4px;
  pointer-events: none;
  strong {
    font-size: 24px;
  }
}
</style>
