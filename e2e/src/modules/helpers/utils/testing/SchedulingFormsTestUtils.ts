/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { expect, Locator, Page, Response } from '@playwright/test';
import { StatusCodes } from 'http-status-codes';
import { chunk } from 'lodash-es';
import { clusterApi } from '../../../api';
import {
    Action,
    Permission,
    ResourceType,
    Role,
    RoleCreationFields,
    ScopeType
} from '../../../api/apis/authorizationApi/generated/model/models';
import {
    MetricsResponse,
    MetricsType,
    Nodepool,
    NodepoolPhase,
    SchedulingCapabilities
} from '../../../api/apis/clusterApi';
import { UserPostResponse } from '../../../api/apis/identityManagerApi/generated/model/models';
import { Department, Project } from '../../../api/apis/orgUnitApi';
import { kubeCli } from '../../../cli';
import { AuthPage } from '../../../ui/runaiV2/pages/AuthPage';
import { DepartmentPage } from '../../../ui/runaiV2/pages/DepartmentPage';
import { SchedulingMode } from '../../../ui/runaiV2/pages/NodePoolPage';
import { OrgUnitsForm } from '../../../ui/runaiV2/pages/OrgUnitsForm';
import { ProjectPage } from '../../../ui/runaiV2/pages/ProjectPage';
import {
    authUtils,
    authorizationUtils,
    config,
    flowRootState,
    logger,
    nodePoolUtils,
    objectGenerator,
    orgUnitUtils,
    usersManager,
    Utils,
    waitUtils
} from '../../index';
import { SchedulingPool } from '../../models/orgUnitScheduling';

type OrgUnitKind = 'departments' | 'projects';

export const ORG_UNIT_API = '/api/v1/org-unit';
export const NODE_POOLS_API = '/api/v1/node-pools';

export function schedulingCleanupError(error: unknown): string {
    if (error instanceof Error && 'statusCode' in error && typeof error.statusCode === 'number') {
        return `${error.name} (HTTP ${error.statusCode})`;
    }
    return error instanceof Error ? error.message : String(error);
}

export async function runCleanups(cleanups: Array<() => Promise<void>>): Promise<string[]> {
    const errors: string[] = [];
    for (const cleanup of cleanups) {
        try {
            await cleanup();
        } catch (error) {
            const message = schedulingCleanupError(error);
            logger.error(`Cleanup step failed: ${message}`);
            errors.push(message);
        }
    }
    return errors;
}

export class SchedulingFormResources {
    private readonly names = { departments: new Set<string>(), projects: new Set<string>() };

    newName(kind: OrgUnitKind, prefix: string): string {
        const name = objectGenerator.generateShortNameByPrefix(prefix, 8);
        this.names[kind].add(name);
        return name;
    }

    async createDepartment(nodePoolId: string, guaranteedGpu = 0): Promise<Department> {
        const name = this.newName('departments', 'wizard-fixture');
        const { body, response } = await orgUnitUtils.createDepartmentApi({
            name,
            clusterId: flowRootState.cluster.uuid,
            resources: [
                orgUnitUtils.buildNodePoolResources({ nodePoolId }, { gpu: { deserved: guaranteedGpu } })
            ]
        });
        expect(response.statusCode).toBe(StatusCodes.CREATED);
        logger.info(
            `Created department fixture ${body.name} (${body.id}) on pool ${nodePoolId} (guaranteed GPUs=${guaranteedGpu})`
        );
        return body;
    }

    async createProject(department: Department, nodePoolId: string): Promise<Project> {
        const name = this.newName('projects', 'wizard-fixture');
        const project = await orgUnitUtils.createProject({
            name,
            parentId: department.id,
            clusterId: department.clusterId,
            resources: [orgUnitUtils.buildNodePoolResources({ nodePoolId })]
        });
        logger.info(
            `Created project fixture ${project.name} (${project.id}) under department ${department.name}`
        );
        return project;
    }

    async cleanup(): Promise<void> {
        const clusterId = flowRootState.cluster.uuid;
        const errors: string[] = [];

        // Look up the reserved names even when the create response or a later UI assertion fails.
        for (const name of this.names.projects) {
            try {
                const projects = await orgUnitUtils.getProjectsByClusterId(clusterId, undefined, { name });
                for (const project of projects) {
                    if (project.name === name && project.clusterId === clusterId) {
                        const namespace =
                            project.status?.namespace || Utils.namespaceFromProjectName(project.name);
                        try {
                            // A create response can arrive before the cluster provisions the namespace.
                            await waitUtils.waitForNamespaceToExist(namespace, 30);
                        } finally {
                            await orgUnitUtils.cleanupSchedulingProject({
                                kind: 'project',
                                id: project.id,
                                name: project.name,
                                namespace
                            });
                        }
                    }
                }
                this.names.projects.delete(name);
            } catch (error) {
                errors.push(`Project ${name}: ${schedulingCleanupError(error)}`);
            }
        }
        for (const name of this.names.departments) {
            try {
                const departments = await orgUnitUtils.getDepartments(undefined, { name });
                for (const department of departments) {
                    if (department.name === name && department.clusterId === clusterId) {
                        await orgUnitUtils.cleanupSchedulingDepartment({
                            kind: 'department',
                            id: department.id,
                            name
                        });
                    }
                }
                this.names.departments.delete(name);
            } catch (error) {
                errors.push(`Department ${name}: ${schedulingCleanupError(error)}`);
            }
        }
        expect(
            { projects: [...this.names.projects], departments: [...this.names.departments], errors },
            'Temporary Scheduling Forms resources could not be deleted'
        ).toEqual({ projects: [], departments: [], errors: [] });
    }
}

type PermissionGrant = Pick<Permission, 'resourceType' | 'actions'>;

export class SchedulingFormsPermissions {
    private readonly users = new Set<UserPostResponse>();

    private readonly roleIds: number[] = [];

    async createUser(prefix: string): Promise<UserPostResponse> {
        const email = objectGenerator.generateEmailByPrefixWithRandom(prefix, 8);
        const { response, body } = await usersManager.createLocalUser(
            flowRootState.users.system_administrator.accessToken,
            email,
            false,
            false
        );
        expect(response.statusCode).toBe(StatusCodes.CREATED);
        this.users.add(body);
        logger.info(`Created temporary user ${body.username}`);
        return body;
    }

    async createRole(prefix: string, grants: PermissionGrant[]): Promise<Role> {
        const available = await authorizationUtils.getUserPermissions(
            flowRootState.users.system_administrator.accessToken
        );
        const rolePermissions = grants.map(({ resourceType, actions }) => {
            const permission = available.find((candidate) => candidate.resourceType === resourceType);
            expect(permission, `Missing permission definition for ${resourceType}`).toBeDefined();
            return { ...permission, actions };
        });
        const role = await authorizationUtils.createCustomRole(
            objectGenerator.generateShortNameByPrefix(prefix, 8),
            'Temporary Scheduling Forms UI permissions',
            rolePermissions,
            undefined,
            flowRootState.users.system_administrator.accessToken,
            RoleCreationFields.ScopeTypeEnum.Tenant,
            String(flowRootState.cluster.tenantId),
            true
        );
        this.roleIds.push(role.id);
        logger.info(`Created custom role ${role.name} (${role.id})`);
        return role;
    }

    async grant(user: UserPostResponse, role: Role, scope: ScopeType, id: string): Promise<void> {
        await authorizationUtils.createAccessRuleForUser(
            flowRootState.users.system_administrator.accessToken,
            user.username,
            role.id,
            undefined,
            id,
            scope
        );
    }

    async cleanup(): Promise<void> {
        const token = flowRootState.users.system_administrator.accessToken;
        const errors: string[] = [];
        for (const user of this.users) {
            try {
                const rules = await authorizationUtils.getAccessRulesByUserName(user.username, token);
                const ruleIds = (rules ?? [])
                    .filter((rule) => rule.subjectId === user.username)
                    .map((rule) => String(rule.id));
                const remainingRuleIds = new Set(ruleIds);
                for (const batch of chunk(ruleIds, 100)) {
                    try {
                        const { body } = await authorizationUtils.batchDeleteAccessRules(batch, token);
                        for (const id of body.succeeded ?? []) remainingRuleIds.delete(id);
                    } catch (error) {
                        errors.push(
                            `Delete access rules for ${user.username}: ${schedulingCleanupError(error)}`
                        );
                    }
                }
                expect([...remainingRuleIds], `Access rules still present for ${user.username}`).toEqual([]);
                await usersManager.deleteLocalUser(token, user.id);
                this.users.delete(user);
                logger.info(`Deleted temporary user ${user.username}`);
            } catch (error) {
                errors.push(`${user.username}: ${schedulingCleanupError(error)}`);
            }
        }
        await authorizationUtils.cleanupRoles(this.roleIds);
        expect(
            { users: [...this.users].map(({ username }) => username), roles: this.roleIds, errors },
            'Temporary Scheduling Forms permissions could not be removed'
        ).toEqual({ users: [], roles: [], errors: [] });
    }
}

export async function withSchedulingFormUser(
    administratorPage: Page,
    user: UserPostResponse,
    verify: (page: Page) => Promise<void>,
    required?: { resource: ResourceType; action: Action }[]
): Promise<void> {
    if (required?.length) {
        const token = await authUtils.authenticateUser(user.username, user.tempPassword);
        await waitUtils.waitForUserPermissions(token.accessToken, required);
    }
    const context = await administratorPage.context().browser().newContext();
    try {
        logger.info(`Opening scheduling form session as ${user.username}`);
        const page = await context.newPage();
        await new AuthPage(page).signIn(user.username, user.tempPassword);
        await verify(page);
    } finally {
        await context.close();
    }
}

export const wizardBootstrapGrants: PermissionGrant[] = [
    { resourceType: ResourceType.Settings, actions: [Action.Read] },
    { resourceType: ResourceType.SecuritySettings, actions: [Action.Read] },
    { resourceType: ResourceType.Tenant, actions: [Action.Read] },
    { resourceType: ResourceType.ClustersMinimal, actions: [Action.Read] },
    { resourceType: ResourceType.NodepoolsMinimal, actions: [Action.Read] }
];

export async function openNewDepartment(page: Page, name: string): Promise<DepartmentPage> {
    const departmentPage = new DepartmentPage(page);
    await page.goto(new URL('/departments', config.tenantUrl).href);
    await departmentPage.clickOnAddNewDepartment();
    await new OrgUnitsForm(page).closeTourModalIfAppear();
    const cluster = page.getByRole('combobox', { name: 'Cluster', exact: true });
    const clusterName = flowRootState.cluster.name;
    if (!(await cluster.inputValue()).includes(clusterName)) {
        await cluster.click();
        await page
            .getByRole('option')
            .filter({ has: page.getByText(clusterName, { exact: true }) })
            .click();
    }
    await page.locator(departmentPage.departmentNameInput).fill(name);
    return departmentPage;
}

export async function openNewProject(page: Page, department: Department, name: string): Promise<ProjectPage> {
    const projectPage = new ProjectPage(page);
    await page.goto(new URL('/projects', config.tenantUrl).href);
    await projectPage.clickOnAddNewProjectBtn();
    await new OrgUnitsForm(page).closeTourModalIfAppear();
    await projectPage.assetsScopeSection.selectDepartmentByPath(flowRootState.cluster.name, department.name);
    await projectPage.fillProjectName(name);
    return projectPage;
}

export function waitForPost(page: Page, pathname: string): Promise<Response> {
    return page.waitForResponse(
        (response) => response.request().method() === 'POST' && new URL(response.url()).pathname === pathname
    );
}

export async function createOrgUnitThroughForm<T extends Department | Project>(
    page: Page,
    kind: OrgUnitKind,
    submit: () => Promise<void>
): Promise<T> {
    const [response] = await Promise.all([waitForPost(page, `${ORG_UNIT_API}/${kind}`), submit()]);
    expect(response.status()).toBe(StatusCodes.CREATED);
    const created: T = await response.json();
    logger.info(`Created ${kind.slice(0, -1)} ${created.name} (${created.id}) via UI form`);
    return created;
}

export async function rejectSchedulingWrites(page: Page): Promise<string[]> {
    const writes: string[] = [];
    await page.route(
        /\/api\/v1\/(?:node-pools|org-unit\/(?:departments|projects)|workloads)(?:[/?]|$)/,
        async (route) => {
            const request = route.request();
            if (['POST', 'PUT', 'PATCH', 'DELETE'].includes(request.method())) {
                writes.push(`${request.method()} ${new URL(request.url()).pathname}`);
                await route.abort('blockedbyclient');
            } else {
                await route.continue();
            }
        }
    );
    return writes;
}

export const schedulingModeCapabilities: Record<SchedulingMode, SchedulingCapabilities> = {
    proportional: { quota: false, cpuQuota: false, limits: false, ranks: false, adjustableWeights: true },
    ranked: { quota: false, cpuQuota: false, limits: false, ranks: true, adjustableWeights: true },
    guaranteed: { quota: true, cpuQuota: false, limits: false, ranks: true, adjustableWeights: false }
};

export class NodePoolDiscoveryFixture {
    readonly name = objectGenerator.generateShortNameByPrefix('wizard-discovery', 8);

    readonly key = `0.e2e.run.ai/${this.name}`;

    private readonly submissions: Promise<unknown>[] = [];

    private labeledNode?: string;

    async labelMatchingGpuNode(): Promise<void> {
        const defaultPool = await nodePoolUtils.getDefaultNodePoolFromCluster(
            flowRootState.users.system_administrator.accessToken
        );
        const { items } = await kubeCli.getNodes('nvidia.com/gpu.count');
        const node = items.find(
            (candidate) =>
                defaultPool.status?.nodes?.includes(candidate.metadata.name) &&
                Number(candidate.status.allocatable?.['nvidia.com/gpu']) > 0 &&
                !candidate.spec.unschedulable &&
                candidate.status.conditions?.some(({ type, status }) => type === 'Ready' && status === 'True')
        );
        expect(node, 'A Ready GPU worker on the default pool is required for discovery').toBeDefined();
        this.labeledNode = node.metadata.name;
        await kubeCli.labelNode(this.labeledNode, this.key, this.name);
        expect(await kubeCli.getNodeLabels(this.labeledNode)).toHaveProperty([this.key], this.name);
        logger.info(`Labeled GPU node ${this.labeledNode} with ${this.key}=${this.name}`);
    }

    async createReadySchedulingPool(capabilities: SchedulingCapabilities): Promise<Nodepool> {
        await this.labelMatchingGpuNode();
        const created = await nodePoolUtils.createSchedulingPool(capabilities, this.key, [], this.name);
        expect(created.statusCode).toBe(StatusCodes.CREATED);
        const pool = await nodePoolUtils.waitForClusterNodePoolPhase(
            created.nodePoolId,
            [NodepoolPhase.Ready],
            90
        );
        expect(pool.phase).toBe(NodepoolPhase.Ready);
        expect(pool.schedulingCapabilities).toMatchObject({ ...capabilities });
        expect(pool.status.nodes).toEqual([this.labeledNode]);
        logger.info(`Created Ready scheduling pool ${pool.name} (${pool.id}) on node ${this.labeledNode}`);
        return pool;
    }

    async mockSelectorOptions(page: Page): Promise<void> {
        const clusterId = encodeURIComponent(flowRootState.cluster.uuid);
        // Expose an unused selector in the UI without modifying Kubernetes node labels.
        await page.route(`**/api/v1/clusters/${clusterId}/nodes/labels/keys*`, (route) =>
            route.fulfill({ json: [this.key] })
        );
        await page.route(`**/api/v1/clusters/${clusterId}/nodes/labels/values*`, (route) =>
            route.fulfill({ json: [this.name] })
        );
    }

    async holdDiscovery(page: Page): Promise<{ created: Nodepool[]; polls: string[] }> {
        const created: Nodepool[] = [];
        const polls: string[] = [];
        await page.route(`**${NODE_POOLS_API}`, async (route) => {
            if (route.request().method() !== 'POST' || route.request().postDataJSON().name !== this.name) {
                await route.continue();
                return;
            }
            const submission = route.fetch({ timeout: 15000 });
            this.submissions.push(submission);
            const response = await submission;
            if (response.status() !== StatusCodes.CREATED) {
                await route.fulfill({ response });
                return;
            }
            const pool: Nodepool = await response.json();
            const undiscovered = {
                ...pool,
                phase: NodepoolPhase.Creating,
                gpuTypes: [],
                status: { ...pool.status, nodes: [] }
            };
            created.push(pool);
            if (created.length === 1) {
                const path = `${NODE_POOLS_API}/${encodeURIComponent(pool.id)}`;
                await page.route(`**${path}`, async (discovery) => {
                    if (discovery.request().method() !== 'GET') {
                        await discovery.continue();
                        return;
                    }
                    polls.push(pool.id);
                    await discovery.fulfill({ json: undiscovered });
                });
            }
            await route.fulfill({ response, json: undiscovered });
        });
        return { created, polls };
    }

    async savedPools(): Promise<Nodepool[]> {
        const pools = await nodePoolUtils.getAllNodePoolsByClusterAndValidate(undefined, undefined, [
            `name==${this.name}`
        ]);
        return pools.filter((pool) => pool.name === this.name && pool.labelKey === this.key);
    }

    async cleanup(): Promise<void> {
        try {
            await Promise.allSettled(this.submissions);
            for (const pool of await this.savedPools()) {
                expect(pool.isDefault).toBe(false);
                if (pool.phase !== NodepoolPhase.Deleting) {
                    await clusterApi.nodepoolsApi.deleteNodepool(pool.id);
                    logger.info(`Deleted discovery pool ${pool.name} (${pool.id})`);
                }
            }
            await expect.poll(() => this.savedPools(), { timeout: 60_000 }).toEqual([]);
        } finally {
            if (this.labeledNode && (await kubeCli.getNodeLabels(this.labeledNode))[this.key] === this.name) {
                await kubeCli.unLabelNode(this.labeledNode, this.key);
                expect(await kubeCli.getNodeLabels(this.labeledNode)).not.toHaveProperty([this.key]);
                logger.info(`Removed label ${this.key} from node ${this.labeledNode}`);
            }
        }
    }
}

export async function createSchedulingModePool(
    pools: SchedulingPool[],
    mode: SchedulingMode,
    overrides: Partial<SchedulingCapabilities> = {}
): Promise<Nodepool> {
    const capabilities = { ...schedulingModeCapabilities[mode], ...overrides };
    const created = await nodePoolUtils.createSchedulingPool(
        capabilities,
        '0.e2e.run.ai/scheduling-forms',
        pools
    );
    expect(created.statusCode).toBe(StatusCodes.CREATED);
    const pool = await nodePoolUtils.waitForClusterNodePoolPhase(created.nodePoolId, [NodepoolPhase.Empty]);
    expect(pool.schedulingCapabilities).toMatchObject(capabilities);
    logger.info(`Created ${mode} scheduling pool ${pool.name} (${pool.id})`);
    return pool;
}

export async function createSchedulingWizardPool(pools: SchedulingPool[], limits = false): Promise<Nodepool> {
    return createSchedulingModePool(pools, 'guaranteed', { limits });
}

export async function mockSchedulingGpuCapacity(
    page: Page,
    pool: Nodepool,
    gpus?: number
): Promise<MetricsResponse[]> {
    const inventoryPath = `${NODE_POOLS_API}/${encodeURIComponent(pool.id)}`;
    const metricsPath = `/api/v1/clusters/${encodeURIComponent(pool.clusterId)}/nodepools/${encodeURIComponent(pool.name)}/metrics`;

    await page.route(
        (url) => url.pathname === inventoryPath,
        async (route) => {
            if (route.request().method() !== 'GET') {
                await route.fallback();
                return;
            }
            const response = await route.fetch();
            expect(response.ok()).toBe(true);
            const inventory: Nodepool = await response.json();
            await route.fulfill({
                response,
                json: {
                    ...inventory,
                    phase: NodepoolPhase.Ready,
                    status: undefined,
                    gpuTypes: undefined
                }
            });
        }
    );

    const metrics: MetricsResponse = {
        measurements:
            gpus === undefined
                ? []
                : [
                      {
                          type: String(MetricsType.TotalGpu),
                          values: [{ timestamp: new Date(), value: String(gpus) }]
                      }
                  ]
    };
    const responses: MetricsResponse[] = [];
    await page.route(
        (url) => url.pathname === metricsPath,
        async (route) => {
            await route.fulfill({ json: metrics });
            responses.push(metrics);
        }
    );
    return responses;
}

export function entityRow(page: Page, name: string): Locator {
    return page.getByRole('row').filter({ has: page.getByText(name, { exact: true }) });
}

export async function expectAdministratorGrant(
    page: Page,
    user: UserPostResponse,
    scope: ScopeType,
    id: string,
    role: string
): Promise<void> {
    await page.locator(new OrgUnitsForm(page).accessRulesStepDiv).click();
    await expect(
        page.locator('.access-rules-step').getByText(`Subject: ${user.username}`, { exact: true })
    ).toBeVisible();
    const roles = await authorizationUtils.getRoles();
    const expectedRole = roles.find((candidate) => candidate.name === role);
    expect(expectedRole).toBeDefined();
    await expect
        .poll(() => authorizationUtils.getAccessRulesByUserName(user.username))
        .toEqual(
            expect.arrayContaining([
                expect.objectContaining({ roleId: expectedRole.id, scopeType: scope, scopeId: id })
            ])
        );
}
