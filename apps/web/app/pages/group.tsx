import { useParams } from "@tanstack/react-router";
import { GroupDetailView } from "@/components/groups/group-detail";

export function GroupPage() {
  const { id } = useParams({ from: "/app/settings/groups/$id" });
  return <GroupDetailView key={id} id={id} />;
}
