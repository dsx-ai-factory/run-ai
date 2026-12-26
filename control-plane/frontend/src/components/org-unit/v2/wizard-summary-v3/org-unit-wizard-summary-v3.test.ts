/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { describe, it, expect } from "vitest";
import { defineComponent, h } from "vue";
import { mount } from "@vue/test-utils";
import { Quasar } from "quasar";
import { RunaiTooltip } from "@/components/common/runai-tooltip";
import { provideWizardPreview } from "@/composables/org-unit/use-wizard-preview.composable";
import { EQuotaEntity } from "@/models/resource.model";
import type { SchedulingRules } from "@/swagger-models/org-unit-service-client";
import OrgUnitWizardSummaryV3, { type IProps } from "./org-unit-wizard-summary-v3.vue";

const mountSummary = (props: Partial<IProps> = {}, previewRules?: SchedulingRules | null) => {
  const Host = defineComponent({
    setup() {
      const preview = provideWizardPreview();
      if (previewRules !== undefined) preview.updatePreview("schedulingRules", { schedulingRules: previewRules });
      return () => h(OrgUnitWizardSummaryV3, { entityType: EQuotaEntity.department, accessRulesCount: 0, ...props });
    },
  });
  return mount(Host, { global: { plugins: [Quasar] } });
};

const sectionValue = (wrapper: ReturnType<typeof mountSummary>, aid: string) =>
  wrapper.find(`[aid="wizard-summary-${aid}"] .summary-section-value`).text();

describe("OrgUnitWizardSummaryV3", () => {
  it("shows the design's sections in order", () => {
    const wrapper = mountSummary();

    expect(wrapper.findAll(".summary-section-title").map((title) => title.text())).toEqual([
      "Cluster",
      "Administrator(s)",
      "Resources",
      "Projects",
      "Scheduling rules",
      "Access rules",
    ]);
  });

  it("leaves the sections that aren't filled yet unset", () => {
    const wrapper = mountSummary();

    for (const aid of ["cluster", "administrators", "resources", "projects"]) {
      expect(sectionValue(wrapper, aid)).toBe("-");
    }
  });

  it("shows the cluster and how many administrators are set", () => {
    const wrapper = mountSummary({ clusterName: "tokyo", administratorsCount: 2 });

    expect(sectionValue(wrapper, "cluster")).toBe("tokyo");
    expect(sectionValue(wrapper, "administrators")).toBe("2");
  });

  it("shows how many projects the department has", () => {
    const wrapper = mountSummary({ projectsCount: 0 });

    expect(sectionValue(wrapper, "projects")).toBe("0");
  });

  it("counts the scheduling rules that are set and shows the access rules count", () => {
    const wrapper = mountSummary({
      accessRulesCount: 3,
      schedulingRules: { interactiveJobTimeLimitSeconds: 60, trainingJobTimeLimitSeconds: null } as SchedulingRules,
    });

    expect(sectionValue(wrapper, "scheduling-rules")).toBe("1");
    expect(sectionValue(wrapper, "access-rules")).toBe("3");
  });

  it("counts the scheduling rules being edited before they are saved", () => {
    const wrapper = mountSummary({ schedulingRules: null }, {
      interactiveJobTimeLimitSeconds: 60,
      trainingJobTimeLimitSeconds: 120,
    } as SchedulingRules);

    expect(sectionValue(wrapper, "scheduling-rules")).toBe("2");
  });

  it("explains the sections for the entity", () => {
    const wrapper = mountSummary();

    expect(wrapper.findAllComponents(RunaiTooltip).map((tooltip) => tooltip.props("tooltipText"))).toEqual([
      "Department administrators can manage the department and its projects",
      "All the resources available for matching labeled nodes within the node pool",
      "Apply resource and runtime restrictions to all workloads associated with the department",
      "Authorize access to this department",
    ]);
  });

  it("shows a project under its department, with no Projects section", () => {
    const wrapper = mountSummary({ entityType: EQuotaEntity.project, departmentName: "research" });

    expect(wrapper.findAll(".summary-section-title").map((title) => title.text())).toEqual([
      "Department",
      "Administrator(s)",
      "Resources",
      "Scheduling rules",
      "Access rules",
    ]);
    expect(sectionValue(wrapper, "department")).toBe("research");
    expect(wrapper.findAllComponents(RunaiTooltip).map((tooltip) => tooltip.props("tooltipText"))).toContain(
      "Project administrators can manage the project",
    );
  });

  it("lists each node pool with its GPU values under Resources", () => {
    const wrapper = mountSummary({
      nodePoolResources: [
        { name: "default", details: ["Guaranteed GPUs 3"] },
        { name: "np-2", details: [] },
      ],
    });

    expect(
      wrapper.findAll('[aid="wizard-summary-resources"] .summary-section-value').map((line) => line.text()),
    ).toEqual(["default", "Guaranteed GPUs 3", "np-2"]);
    expect(wrapper.findAll(".summary-pools .text-b-sub").map((name) => name.text())).toEqual(["default", "np-2"]);
  });
});
