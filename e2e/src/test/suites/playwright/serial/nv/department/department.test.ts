/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { expect, test } from '@playwright/test';
import { StatusCodes } from 'http-status-codes';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import {
    Action,
    ResourceType,
    ScopeType
} from '../../../../../../modules/api/apis/authorizationApi/generated/model/models';
import { Project } from '../../../../../../modules/api/apis/orgUnitApi';
import { runaiCliV2 } from '../../../../../../modules/cli';
import { ConfigFlags } from '../../../../../../modules/cli/tools/RunaiCliV2.constants';
import {
    authorizationUtils,
    config,
    flowRootState,
    nodePoolUtils,
    orgUnitUtils,
    tags
} from '../../../../../../modules/helpers';
import {
    supportedFrom,
    SupportedVersions
} from '../../../../../../modules/helpers/utils/SupporetedEnvsUtils';
import {
    createOrgUnitThroughForm,
    openNewProject,
    SchedulingFormResources,
    SchedulingFormsPermissions,
    withSchedulingFormUser,
    wizardBootstrapGrants
} from '../../../../../../modules/helpers/utils/testing/SchedulingFormsTestUtils';
import { BrowserEngine } from '../../../../../../modules/ui/runaiV2/pages/BrowserEngine';

test.use({ testIdAttribute: 'aid' });

test.describe(
    'Department E2E Tests, tags: ' + tags.teams.loong + ' ' + tags.tool.ui + ' ' + tags.resource.department,
    () => {
        supportedFrom(SupportedVersions.V3_1)(function () {
            test('T3929487: Department administrator can list all projects under the department', async ({}, testInfo) => {
                const resources = new SchedulingFormResources();
                const permissions = new SchedulingFormsPermissions();
                const browser = new BrowserEngine();
                const projectNames: string[] = [];
                try {
                    const pool = await nodePoolUtils.getDefaultNodePoolFromCluster(
                        flowRootState.users.system_administrator.accessToken
                    );
                    expect(pool.schedulingCapabilities?.quota).toBe(true);
                    const department = await resources.createDepartment(pool.id, 3);
                    const administrator = await permissions.createUser('wizard-department-cli');
                    const roles = await authorizationUtils.getRoles();
                    const role = roles.find((candidate) => candidate.name === 'Department administrator');
                    expect(role).toBeDefined();
                    await permissions.grant(administrator, role, ScopeType.Department, department.id);
                    const bootstrapRole = await permissions.createRole(
                        'wizard-cli-settings',
                        wizardBootstrapGrants
                    );
                    await permissions.grant(
                        administrator,
                        bootstrapRole,
                        ScopeType.Tenant,
                        String(flowRootState.cluster.tenantId)
                    );

                    const page = await browser.start();
                    await test.step('Create three Projects using the V3 Project form', async () => {
                        await withSchedulingFormUser(
                            page,
                            administrator,
                            async (admin) => {
                                for (let index = 0; index < 3; index++) {
                                    const name = resources.newName('projects', 'wizard-cli-project');
                                    await openNewProject(admin, department, name);
                                    const project = await createOrgUnitThroughForm<Project>(
                                        admin,
                                        'projects',
                                        () => admin.getByTestId('wizard-primary-btn').click()
                                    );
                                    await expect(
                                        admin.getByTestId('wizard-step-item-gpu-quota')
                                    ).toHaveAttribute('aria-current', 'step');
                                    await expect(
                                        admin.getByTestId('wizard-step-item-gpu-quota')
                                    ).toHaveAttribute('aria-label', 'GPU allocation');
                                    expect(project).toMatchObject({ name, parentId: department.id });
                                    const result = await orgUnitUtils.patchResources(
                                        { kind: 'project', id: project.id },
                                        [
                                            orgUnitUtils.buildNodePoolResources(
                                                { nodePoolId: pool.id },
                                                { gpu: { deserved: 1 } }
                                            )
                                        ]
                                    );
                                    expect(result.response.statusCode).toBe(StatusCodes.OK);
                                    projectNames.push(name);
                                }
                            },
                            [{ resource: ResourceType.Project, action: Action.Create }]
                        );
                    });

                    await test.step('List the new Projects as the same Department administrator through the CLI', async () => {
                        const configPath = await mkdtemp(join(tmpdir(), 'department-cli-'));
                        try {
                            const cli = runaiCliV2.withConfigPath(configPath);
                            cli.configSet(ConfigFlags.setAutoUpdate, 'disabled');
                            cli.configSet(ConfigFlags.setInteractive, 'disabled');
                            cli.configSet(ConfigFlags.setControlPlane, config.tenantUrl);
                            cli.configSet(ConfigFlags.setAuthServer, config.appUrl);
                            cli.loginAsUser(administrator.username, administrator.tempPassword);
                            cli.clusterSet(flowRootState.cluster.name);
                            const { stdout } = cli.list('project');
                            for (const name of projectNames) expect(stdout).toContain(name);
                        } finally {
                            await rm(configPath, { recursive: true, force: true });
                        }
                    });
                } finally {
                    try {
                        if (browser.currentPage)
                            await browser.stopAndArchive(testInfo, 'dept-admin-list-projects');
                    } finally {
                        try {
                            await permissions.cleanup();
                        } finally {
                            await resources.cleanup();
                        }
                    }
                }
            });
        });
    }
);
