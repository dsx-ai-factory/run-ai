/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { BaseV2Page } from './BaseV2Page';
import { expect } from '@playwright/test';
import { Locator, Page, Response } from 'playwright';
import { NodePoolCreateRequest, PlacementStrategy } from '../../../api/apis/backendClusterApi';
import { config, logger, nodePoolUtils, waitUtils } from '../../../helpers';
import { MENU_SUB_ITEMS, MENU_SUBJECT_NAMES } from '../../utils/sidenavUtils';
import { QTable } from '../components/QTable';

const NODE_POOLS_PATH = '/node-pools';
const WAIT_FOR_NODE_POOL_REMOVED_MSG = 'wait for node pool to remove from table';

export type SchedulingMode = 'proportional' | 'ranked' | 'guaranteed';

export class NodePoolPage extends BaseV2Page {
    //tabs
    nodePoolsTab: string;

    //table elements
    addNewNodePoolBtn: string;

    nodePoolStatusCol: string;

    nodePoolNameCol: string;

    nodePoolNodesCol: string;

    deleteNodePoolModalBtn: string;

    //create / edit form elements
    nodePoolNameInput: string;

    nodePoolLabelKeyInput: string;

    nodePoolLabelValueInput: string;

    saveNodePoolBtn: string;

    editNodePoolBtn: string;

    editTopologyBtn: string;

    createNodePoolCloseBtn: string;

    createNodePoolContinueBtn: string;

    topologyStepBtn: string;

    placementSection: string;

    gpuPlacementRadioBinpack: string;

    gpuPlacementRadioSpread: string;

    cpuPlacementRadioBinpack: string;

    cpuPlacementRadioSpread: string;

    nodePoolLabelKey: string;

    networkTopologyComboboxName: string;

    mnnvlIsPresentDiv: string;

    nodePoolTopoCol: string;

    newNetworkTopologyButton: string;

    topoNameInput: string;

    topoLabelKeyInput: string;

    topoLabelBtn: string;

    saveTopoBtn: string;

    topoModalSearchInput: string;

    topoModalLabels: string;

    networkTopologySection: string;

    tableRow: string;

    qTable: QTable;

    constructor(page: Page) {
        super(page);

        this.nodePoolsTab = 'a[href="/nodes/node-pool"]';
        this.mainPageTab = '[aid="menu-icon-nodes"]';
        this.subjectItem = `[aid="${MENU_SUBJECT_NAMES.Resources}"]`;
        this.subMenuItem = `[aid="${MENU_SUB_ITEMS.NodePools}"]`;

        this.addNewNodePoolBtn = '[aid="primary-cta-btn"]';
        this.nodePoolNameInput = '[aid="node-pool-name"]';
        this.nodePoolLabelKeyInput = '[aid="node-pool-label-key"]';
        this.nodePoolLabelValueInput = '[aid="node-pool-label-value"]';
        this.saveNodePoolBtn = '[aid="topology-save-close"]';
        this.editNodePoolBtn = '[aid="node-pool-edit-btn"]';
        this.editTopologyBtn = '[aid="topology-btn"]';
        this.createNodePoolCloseBtn = '[aid="create-node-pool-close"]';
        this.createNodePoolContinueBtn = '[aid="create-node-pool-continue"]';
        this.topologyStepBtn = '[aid="wizard-step-item-topology"]:visible';
        this.placementSection = '.placement-section';
        this.nodePoolNameCol = '[aid="name"]';
        this.nodePoolNodesCol = '[aid="nodes"]';
        this.nodePoolStatusCol = '[aid="status"]';
        this.nodePoolTopoCol = '[aid="topology"]';
        this.deleteNodePoolModalBtn = '[aid="delete-modal-delete-button"]';
        this.gpuPlacementRadioBinpack = '[aid="topology-gpu-node-placement"] [aid="radio-option-Bin-pack"]';
        this.gpuPlacementRadioSpread = '[aid="topology-gpu-node-placement"] [aid="radio-option-Spread"]';
        this.cpuPlacementRadioBinpack = '[aid="topology-cpu-node-placement"] [aid="radio-option-Bin-pack"]';
        this.cpuPlacementRadioSpread = '[aid="topology-cpu-node-placement"] [aid="radio-option-Spread"]';
        this.nodePoolLabelKey = 'nvidia.com/gpu.product';
        this.networkTopologyComboboxName = 'Network topology';
        this.mnnvlIsPresentDiv = '[aid="radio-option-MNNVL is present"]';
        this.newNetworkTopologyButton = '[aid="runai-select-custom-btn"]';
        this.topoNameInput = '[aid="network-topology-name-input"]';
        this.topoLabelKeyInput = '[aid="network-topology-label-key-input"]';
        this.topoLabelBtn = '[aid="network-topology-add-label-btn"]';
        this.saveTopoBtn = '[aid="network-topologies-modal-save-button"]';
        this.topoModalSearchInput = '[aid="runai-list-modal-search"]';
        this.topoModalLabels = '[aid="labels"]';
        this.tableRow = '.runai-table-row';
        this.networkTopologySection = '.topology-selection';
        this.qTable = new QTable(page);
    }

    async navigateToNodePools(): Promise<void> {
        await this.goToPage();
        logger.debug('redirect to node pools successfully');
    }

    async submitNodePoolForm(): Promise<void> {
        await this.page.locator(this.saveNodePoolBtn).click();
        await this.page.locator(this.addNewNodePoolBtn).waitFor({ state: 'visible' });
    }

    async openPlacementSection(): Promise<void> {
        await this.toggleFoldingSubSection(this.placementSection, true);
    }

    async openCreateNodePoolForm(
        request: Pick<NodePoolCreateRequest, 'name' | 'labelKey' | 'labelValue'>,
        clusterName?: string
    ): Promise<void> {
        await this.page.locator(this.addNewNodePoolBtn).click();
        if (clusterName) {
            const cluster = this.page.getByRole('combobox', { name: 'Cluster', exact: true });
            if (!(await cluster.inputValue()).includes(clusterName)) {
                await cluster.click();
                await this.page
                    .getByRole('option')
                    .filter({ has: this.page.getByText(clusterName, { exact: true }) })
                    .click();
            }
        }
        await this.fillInputBySelector(this.nodePoolNameInput, request.name);
        if (request.labelKey && request.labelValue) {
            await this.selectOptionByExactValue(this.nodePoolLabelKeyInput, request.labelKey);
            await this.selectOptionByExactValue(this.nodePoolLabelValueInput, request.labelValue);
        }
    }

    private async createNodePool(
        request: NodePoolCreateRequest,
        destination: 'close' | 'continue'
    ): Promise<void> {
        await this.openCreateNodePoolForm(request);
        const submitBtn =
            destination === 'close' ? this.createNodePoolCloseBtn : this.createNodePoolContinueBtn;
        await Promise.all([
            this.page.waitForResponse(
                (response) =>
                    response.request().method() === 'POST' &&
                    new URL(response.url()).pathname === '/api/v1/node-pools'
            ),
            this.page.locator(submitBtn).click()
        ]);
    }

    async createBasicNodePool(request: NodePoolCreateRequest): Promise<void> {
        await this.createNodePool(request, 'close');
        await this.page.locator(this.addNewNodePoolBtn).waitFor({ state: 'visible' });
        logger.debug(`Node pool ${request.name} created successfully`);
        await nodePoolUtils.waitForNodePoolCrdReadyOrEmpty(request.name, 40);
    }

    async createNodePoolWithGpuStrategy(request: NodePoolCreateRequest): Promise<void> {
        const gpuPlacement = request.placementStrategy?.gpu;
        if (!gpuPlacement) {
            await this.createBasicNodePool(request);
            return;
        }

        await this.createNodePool(request, 'continue');
        await this.page.locator(this.topologyStepBtn).click();
        await this.openPlacementSection();
        await this.fillGpuPlacementRadio(gpuPlacement);
        await this.submitNodePoolForm();
        await nodePoolUtils.waitForNodePoolCrdReadyOrEmpty(request.name, 40);
    }

    async deleteNodePoolAndWait(nodePoolName: string): Promise<void> {
        await this.navigateToNodePools();
        const nodePoolIndexRow = await this.getNodePoolRowIndexByName(nodePoolName);
        await this.waitForEmptyStatus(nodePoolIndexRow);
        await this.deleteNodePoolByName(nodePoolName);
        await this.waitForDeletingStatus(nodePoolIndexRow);
        const isNodePoolDeleted = async (): Promise<boolean> => this.isTableNotIncludeNodePool(nodePoolName);
        await waitUtils.waitForCondition(isNodePoolDeleted, WAIT_FOR_NODE_POOL_REMOVED_MSG);
    }

    async waitForStatus(nodePoolIndex: number, status: string): Promise<boolean> {
        const nodePoolStatusCell: Array<string> = await this.page
            .locator(this.nodePoolStatusCol)
            .allTextContents();
        return nodePoolStatusCell[nodePoolIndex] === status;
    }

    async waitForReadyStatus(nodePoolIndex: number): Promise<boolean> {
        return await this.waitForStatus(nodePoolIndex, 'Ready');
    }

    async waitForEmptyStatus(nodePoolIndex: number): Promise<boolean> {
        return await this.waitForStatus(nodePoolIndex, 'Empty');
    }

    async waitForDeletingStatus(nodePoolIndex: number): Promise<boolean> {
        return await this.waitForStatus(nodePoolIndex, 'Deleting...');
    }

    async clickOnNodePoolRowByName(name: string): Promise<void> {
        const nameCell = this.page.getByRole('cell', { name, exact: true });
        await this.page.locator(`${this.tableRow} > td${this.nodePoolNameCol}`).and(nameCell).click();
    }

    async clickOnCellByRowIndex(cell: string, nodePoolIndexRow: number): Promise<void> {
        await this.page.locator(`${cell}>> nth=${nodePoolIndexRow}`).click();
    }

    async clickOnEditButton(): Promise<void> {
        await this.page.locator(this.editNodePoolBtn).click();
    }

    async openSchedulingStep(poolName: string): Promise<void> {
        await this.openWizardEditStep(poolName, 'Scheduling mode', 'scheduling');
    }

    schedulingMode(mode: SchedulingMode): Locator {
        return this.page.locator(`[aid="mode-${mode}"]`);
    }

    async selectSchedulingMode(mode: SchedulingMode): Promise<void> {
        const option = this.schedulingMode(mode);
        await option.click();
        await expect(option).toBeChecked();
        logger.info(`Selected scheduling mode "${mode}"`);
    }

    async saveSchedulingAndClose(): Promise<void> {
        await this.page.locator('[aid="scheduling-save-close"]').click();
        await expect(this.page).toHaveURL((url) => url.pathname === NODE_POOLS_PATH);
        logger.info('Saved scheduling settings and closed wizard');
    }

    async openAdvancedSchedulingSettings(): Promise<Locator> {
        const settings = this.page.locator('aside[aria-label="Advanced settings"]');
        if (!(await settings.isVisible())) {
            await this.page.locator('[aid="advanced-settings"]').click();
        }
        await expect(settings).toBeVisible();
        return settings;
    }

    async moveDepartmentsToRank(departments: string[], rank: string): Promise<void> {
        for (const name of departments) {
            await this.page.getByRole('checkbox', { name: `Select ${name}`, exact: true }).click();
        }
        await this.page.locator('[aid="move-departments"]').click();
        const dialog = this.page.getByRole('dialog', { name: 'Move to Rank' });
        await dialog.getByRole('combobox', { name: 'Destination rank' }).click();
        await this.page.getByRole('option', { name: rank, exact: true }).click();
        await dialog.getByRole('button', { name: /^Move \d+ Department/i }).click();
        await expect(dialog).toBeHidden();
    }

    async expandSchedulingRanks(): Promise<void> {
        const collapsed = await this.page
            .locator('[aid^="rank-"][aria-expanded="false"]')
            .evaluateAll((elements) => elements.map((element) => element.getAttribute('aid')));
        for (const aid of collapsed) await this.page.locator(`[aid="${aid}"]`).click();
    }

    async setSimulatedGpuDemand(slider: Locator, value: number): Promise<void> {
        await slider.evaluate((input: HTMLInputElement, gpus) => {
            input.value = String(gpus);
            input.dispatchEvent(new Event('input', { bubbles: true }));
            input.dispatchEvent(new Event('change', { bubbles: true }));
        }, value);
        await expect(slider).toHaveValue(String(value));
    }

    async openWizardEditStep(poolName: string, menuItem: string, step: string): Promise<void> {
        logger.info(`Opening node pool ${poolName} wizard step "${step}"`);
        await this.page.goto(new URL(NODE_POOLS_PATH, config.tenantUrl).href);
        await this.clickOnNodePoolRowByName(poolName);
        await this.clickOnEditButton();
        await this.page.getByRole('menuitem', { name: menuItem, exact: true }).click();
        await this.page.locator(`[aid="wizard-step-item-${step}"][aria-current="step"]`).waitFor();
    }

    async editDepartmentGpuDraft(
        departmentName: string,
        field: 'Guaranteed GPUs' | 'Max GPU allocation' | 'Weight' | 'Weight within rank',
        value: number | string
    ): Promise<void> {
        const editor = await this.openDepartmentGpuEditor(departmentName, field);
        await editor.getByRole('spinbutton', { name: field, exact: true }).fill(String(value));
        await editor.getByRole('button', { name: /^apply$/i }).click();
        await expect(editor).toBeHidden();
        logger.info(`Updated draft ${field} for ${departmentName} to ${value}`);
    }

    async editGuaranteedGpuDraft(departmentName: string, gpu: number): Promise<void> {
        await this.editDepartmentGpuDraft(departmentName, 'Guaranteed GPUs', gpu);
    }

    async openDepartmentGpuEditor(
        departmentName: string,
        field: 'Guaranteed GPUs' | 'Max GPU allocation' | 'Weight' | 'Weight within rank'
    ): Promise<Locator> {
        const row = this.page
            .getByRole('row')
            .filter({ has: this.page.getByText(departmentName, { exact: true }) });
        if (!(await row.isVisible())) {
            const collapsedRanks = this.page.locator('[aid^="rank-"][aria-expanded="false"]');
            for (const rank of await collapsedRanks.all()) {
                if (await row.isVisible()) break;
                await rank.click();
            }
        }
        await row.getByRole('button', { name: `${field} for ${departmentName}:` }).click();
        const editor = this.page.getByRole('dialog', { name: field, exact: true });
        await expect(editor).toBeVisible();
        await expect(editor.getByRole('progressbar', { name: 'Loading project quotas' })).toBeHidden();
        return editor;
    }

    async clickOnDeleteButton(): Promise<void> {
        await this.page.locator('.runai-action-button:has-text("delete")').click();
    }

    async getNodePoolRowIndexByName(nodePoolName: string): Promise<number> {
        const nodePoolsNames: string[] = await this.page.locator(this.nodePoolNameCol).allTextContents();
        return nodePoolsNames.findIndex((name: string) => name === nodePoolName);
    }

    async deleteNodePoolByName(nodePoolName: string): Promise<void> {
        await this.clickOnNodePoolRowByName(nodePoolName);
        await this.clickOnDeleteButton();
        await this.page.locator(this.deleteNodePoolModalBtn).click();
    }

    async getNodePoolsNames(): Promise<string[]> {
        return await this.page.locator(this.nodePoolNameCol).allTextContents();
    }

    async isTableIncludeNodePool(nodePoolName: string): Promise<boolean> {
        const nodePoolsNames: string[] = await this.getNodePoolsNames();
        return nodePoolsNames.includes(nodePoolName);
    }

    async isTableNotIncludeNodePool(nodePoolName: string): Promise<boolean> {
        const nodePoolsNames: string[] = await this.getNodePoolsNames();
        return !nodePoolsNames.includes(nodePoolName);
    }

    async fillCpuPlacementRadio(input: PlacementStrategy.CpuEnum): Promise<void> {
        switch (input) {
            case PlacementStrategy.CpuEnum.Binpack:
                await this.page.locator(this.cpuPlacementRadioBinpack).click();
                break;
            case PlacementStrategy.CpuEnum.Spread:
                await this.page.locator(this.cpuPlacementRadioSpread).click();
                break;
        }
    }

    async fillGpuPlacementRadio(input: PlacementStrategy.GpuEnum): Promise<void> {
        switch (input) {
            case PlacementStrategy.GpuEnum.Binpack:
                await this.page.locator(this.gpuPlacementRadioBinpack).click();
                break;
            case PlacementStrategy.GpuEnum.Spread:
                await this.page.locator(this.gpuPlacementRadioSpread).click();
                break;
        }
    }

    async openEditForm(name: string): Promise<void> {
        await this.clickOnNodePoolRowByName(name);
        await this.clickOnEditButton();
        await this.page.locator(this.editTopologyBtn).click();
    }

    async attachTopology(topoName: string): Promise<void> {
        await this.page.getByRole('combobox', { name: this.networkTopologyComboboxName }).click();
        await this.page.getByRole('option', { name: topoName, exact: true }).click();
    }

    async detachTopology(): Promise<void> {
        await this.page.locator(this.networkTopologySection).getByRole('button', { name: 'Clear' }).click();
    }

    async clickMnnvlIsPresent(): Promise<void> {
        await this.page.locator(this.mnnvlIsPresentDiv).click();
    }

    async getNodePoolData(name: string): Promise<Record<string, string>> {
        return await this.qTable.getEntityData('Node pool', name);
    }

    async openNewNetworkTopologyForm(): Promise<void> {
        await this.page.getByRole('combobox', { name: this.networkTopologyComboboxName }).click();
        await this.page.locator(this.newNetworkTopologyButton).click();
    }

    async clickNewTopoLabelBtn(): Promise<void> {
        await this.page.locator(this.topoLabelBtn).click();
    }

    async clickSaveTopoBtn(): Promise<void> {
        await this.page.locator(this.saveTopoBtn).click();
    }

    async fillTopoLabelInputByIndex(index: number, text: string): Promise<void> {
        await this.page.locator(this.topoLabelKeyInput).nth(index).fill(text);
    }

    async fillTopoNameInput(name: string): Promise<void> {
        await this.page.locator(this.topoNameInput).fill(name);
    }

    async createTopo(name: string, labels: string[]): Promise<Response> {
        await this.openNewNetworkTopologyForm();
        await this.fillTopoNameInput(name);

        for (let i = 0; i < labels.length; i++) {
            if (i !== 0) {
                await this.clickNewTopoLabelBtn();
            }
            await this.fillTopoLabelInputByIndex(i, labels[i]);
        }

        const responsePromise = this.page.waitForResponse(
            (response) =>
                response.request().method() === 'POST' &&
                new URL(response.url()).pathname === '/api/v1/network-topologies'
        );
        await this.clickSaveTopoBtn();
        return await responsePromise;
    }

    async clickCancelBtn(): Promise<void> {
        await this.leavePageWithConfirmation();
        await this.page.locator(this.addNewNodePoolBtn).waitFor({ state: 'visible' });
    }

    async openNodePoolTopoModal(nodePoolName: string): Promise<void> {
        const rows = this.locator(this.tableRow);
        const rowCount = await rows.count();

        for (let i = 0; i < rowCount; i++) {
            const row = rows.nth(i);
            const name = await row.locator(this.nodePoolNameCol).textContent();
            if (name === nodePoolName) {
                await row.locator(this.nodePoolTopoCol).click();
                await this.page.waitForLoadState('load');
                await this.page.waitForTimeout(200);
                break;
            }
        }
    }

    async getTopoLabels(): Promise<string[]> {
        await this.page.waitForSelector(this.topoModalLabels, { state: 'visible', timeout: 3000 });
        return await this.page.locator(this.topoModalLabels).allTextContents();
    }
}
