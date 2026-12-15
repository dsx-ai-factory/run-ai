/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

const resources = {
    department: '@department',
    nodepools: '@nodepools',
    metrics: '@metrics',
    deployments: '@deployments',
    projects: '@projects',
    jobs: '@jobs',
    workloads: '@workloads',
    workloadsV2: '@workloads-v2',
    nodes: '@nodes',
    inferenceWorkload: '@inference-workload',
    distInferenceWorkload: '@distributed-inference-workload',
    mimService: '@nim-service',
    patchRunaiConfig: '@patchRunaiConfig',
    applications: '@applications',
    users: '@users',
    authentication: '@authentication',
    ssoConfiguration: '@ssoConfiguration',
    tenant: '@tenant',
    scheduler: '@scheduler',
    workspace: '@workspace',
    credential: '@credential',
    datasource: '@datasource',
    datavolume: '@datavolume',
    environment: '@environment',
    computeResource: '@compute-resource',
    cluster: '@cluster',
    accessRules: '@accessrules',
    roles: '@roles',
    orgTree: '@orgTree',
    policy: '@policy',
    overview: '@overview',
    audit: '@audit',
    templateV2: '@templateV2',
    networkTopologies: '@networkTopologies',
    trainingWorkload: '@training-workload',
    distributedTrainingWorkload: '@distributed-training-workload',
    gatewayApi: '@gateway-api',
    aiApplications: '@ai-applications'
};

// Execution cohorts stay separate from team ownership tags.
const suites = {
    legacySphinx: '@legacy-sphinx'
};

const operations = {
    submit: '@submit'
};

const support = {
    fairness: '@fairness'
};

const tools = {
    ui: '@ui',
    api: '@api',
    kubeCli: '@kubeCli',
    runaiCli: '@runai-cli'
};

const services = {
    datavolume: '@datavolumes-service',
    k8sObjectsTracker: '@k8s-objects-tracker',
    policy: '@policy-service',
    assets: '@assets-service',
    gitSync: '@git-sync',
    workloads: '@workloads',

    identityManager: '@identity-manager',
    keycloak: '@keycloak',
    tenantsManager: '@tenants-manager',
    tempBackendSettings: '@temp-backend-settings',
    clusterService: '@cluster-service',
    clusterInstaller: '@cluster-installer',
    redoc: '@redoc',

    auditService: '@audit-service',
    metricsService: '@metrics-service',
    notificationsService: '@notifications-service',
    notificationsProxy: '@notifications-proxy',
    runaiCli: '@runai-cli',
    runaiExposer: '@runai-exposer',
    frontend: '@frontend',

    orgUnitService: '@org-unit-service',
    authorization: '@authorization',
    authorizationMigrator: '@authorization-migrator',

    agent: '@agent',
    clusterSync: '@cluster-sync',
    projectController: '@project-controller',
    nodepoolController: '@nodepool-controller',
    accessruleController: '@accessrule-controller',
    externalWorkloadIntegrator: '@external-workload-integrator',
    podGroupAssigner: '@pod-group-assigner',

    clusterApi: '@cluster-api',
    workloadOverseer: '@workload-overseer'
};

// Isn't supported yet
const runOn = {
    nightly: '@nightly',
    parallelCI: '@parallel-ci',
    serialCI: '@serial-ci',
    clusterDeletion: '@cluster-deletion',
    preUpgrade: '@pre-upgrade',
    postUpgrade: '@post-upgrade',
    workloadPreUpgrade: '@workload-pre-upgrade',
    workloadPostUpgrade: '@workload-post-upgrade',
    upgradeHealthCheck: '@upgrade-health-check',
    multiTenancyUpgrade: '@multi-tenancy-upgrade',
    dgxc: '@dgxc',
    k8sFlavCertKit: '@k8s-flav-cert-kit-o',
    k8sFlavCertKitTemp: '@k8s-flav-cert-kit-temp',
    k8sFlavWorkloadsKit: '@k8s-flav-workloads-kit',
    networkCert: '@network-cert',
    numa: '@numa',
    basicCI: '@basic-ci'
};

const canonicalTeams = {
    runaiPlatform: '@runai-platform',
    infra: '@infra',
    scheduler: '@scheduler',
    loong: '@loong',
    pegasus: '@pegasus'
};

// Keep unmigrated suites discoverable with their original titles and tags.
export const teams = {
    ...canonicalTeams,
    viper: '@viper',
    phoenix: '@phoenix'
};

// Private selectors and triage still consume the previous names. Keep each
// Playwright tag separate even when both appear in a describe title.
const legacySelectors = new Map([
    [teams.runaiPlatform, teams.viper],
    [teams.infra, teams.phoenix]
]);

function teamTags(team: string): string[] {
    const selector = legacySelectors.get(team);
    return selector ? [team, selector] : [team];
}

const teamByTag = new Map<string, string>();
for (const team of Object.values(canonicalTeams)) {
    for (const tag of teamTags(team)) {
        teamByTag.set(tag, team.slice(1));
    }
}

// Historical Allure results predate the Viper and Phoenix selectors.
teamByTag.set('@suricata', teams.runaiPlatform.slice(1));
teamByTag.set('@griffin', teams.infra.slice(1));
teamByTag.set('@sphinx', teams.infra.slice(1));

function resolveTeam(tag: string): string | undefined {
    // Some existing describe titles leave a comma attached to the Playwright tag.
    return teamByTag.get(`@${tag.replace(/^@|,$/g, '')}`);
}

export function parseTeamTags(title: string, labels: string[] = []): { team?: string; tags: string[] } {
    const matches = title.match(/@[\w-]+/g) ?? [];
    const team = [...labels, ...matches].map(resolveTeam).find(Boolean);
    const tags = matches.filter((tag) => !resolveTeam(tag)).map((tag) => tag.slice(1));
    return { team, tags: [...new Set(tags)] };
}

export function parseAllureTeam(result: {
    fullName?: string;
    name?: string;
    labels?: { name: string; value: string }[];
}): { team?: string; tags: string[] } {
    const labels = result.labels ?? [];
    const tags = labels.filter((label) => label.name === 'tag').map((label) => label.value);
    // Playwright may keep tags only in the describe path. Mocha uses fullName.
    const titles = labels
        .filter((label) => ['titlePath', 'subSuite', 'suite'].includes(label.name))
        .map((label) => label.value);
    return parseTeamTags([result.fullName, ...titles, result.name].join(' '), tags);
}

export function cleanTestTitle(title: string): string {
    return title.replace(/@[\w-]+/g, '').trim();
}

export const tags = {
    teamTags,
    teamTitle: (team: string): string => teamTags(team).join(' '),
    resource: resources,
    support: support,
    tool: tools,
    operations: operations,
    runOn: runOn,
    teams: teams,
    services: services,
    suites: suites
};
