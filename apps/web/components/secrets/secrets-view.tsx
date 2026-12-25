"use client";

import { PageHeader } from "@/components/app";
import { WorkspaceGate } from "@/components/app/workspace-gate";
import { can } from "@/lib/workspace/permissions";
import { NewSecret } from "./new-secret";
import { SecretList } from "./secret-list";

/** Every secret you can open in the workspace, whichever vault it's in. */
export function SecretsView() {
  return (
    <div>
      <WorkspaceGate>
        {(workspace) => (
          <>
            <PageHeader
              title="All secrets"
              description={`Everything you can open in ${workspace.name}, from all its vaults.`}
              actions={
                can(workspace.role, "edit_secrets") ? (
                  <NewSecret className="lg:hidden" />
                ) : undefined
              }
            />
            <div className="mt-8">
              <SecretList key={workspace.id} />
            </div>
          </>
        )}
      </WorkspaceGate>
    </div>
  );
}
