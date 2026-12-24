import type { VaultGrant } from "./vault";

/** People who get the same vaults (ADR-090). */
export interface Group {
  id: string;
  name: string;
  memberCount: number;
  vaultCount: number;
  createdAt: string;
}

export interface GroupMember {
  userId: string;
  email: string;
  fullName: string;
  avatarUrl: string | null;
  role: VaultGrant["role"];
  addedAt: string;
}

export interface GroupVault {
  id: string;
  name: string;
  color: string;
  addedAt: string;
}

export interface GroupDetail extends Group {
  members: GroupMember[];
  vaults: GroupVault[];
}
