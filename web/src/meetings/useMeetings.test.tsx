import { act, renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { errorReply, FakeNetwork, providersFor } from "../testing/fakeApi.tsx";
import { departmentsThatCanCreate } from "./meetingsApi.ts";
import { useCreateMeeting, useMeeting, useMeetings } from "./useMeetings.ts";

const meeting = {
  id: "m-1",
  department_id: "d-1",
  title: "Planejamento",
  agenda: "",
  scheduled_at: null,
  time_zone: "America/Sao_Paulo",
  status: "scheduled",
  confidential: false,
  audio_state: null,
  audio_expires_at: null,
};

describe("meetings hooks", () => {
  it("lists the meetings of the organization", async () => {
    const network = new FakeNetwork().reply("GET /organizations/org-1/meetings", { status: 200, body: { meetings: [meeting] } });
    const { Providers } = providersFor(network);
    const { result } = renderHook(() => useMeetings("org-1"), { wrapper: Providers });
    await waitFor(() => expect(result.current.data).toEqual([meeting]));
  });

  it("reports a meeting the User may not read exactly like a missing one", async () => {
    const network = new FakeNetwork().reply("GET /organizations/org-1/meetings/m-9", errorReply(404, "meeting_not_found"));
    const { Providers } = providersFor(network);
    const { result } = renderHook(() => useMeeting("org-1", "m-9"), { wrapper: Providers });
    await waitFor(() => expect(result.current.isError).toBe(true));
    expect(result.current.error).toMatchObject({ status: 404, code: "meeting_not_found" });
  });

  it("creates a meeting from a title alone and refreshes the list", async () => {
    const network = new FakeNetwork()
      .reply("GET /organizations/org-1/meetings", { status: 200, body: { meetings: [] } }, { status: 200, body: { meetings: [meeting] } })
      .reply("POST /organizations/org-1/departments/d-1/meetings", { status: 201, body: meeting });
    const { Providers } = providersFor(network);
    const { result } = renderHook(() => ({ list: useMeetings("org-1"), create: useCreateMeeting("org-1") }), { wrapper: Providers });
    await waitFor(() => expect(result.current.list.data).toEqual([]));

    await act(() => result.current.create.mutateAsync({ departmentId: "d-1", title: "Planejamento" }));

    expect(network.callsTo("POST /organizations/org-1/departments/d-1/meetings")[0]?.body).toEqual({
      title: "Planejamento",
      agenda: "",
      scheduled_at: null,
      confidential: false,
    });
    await waitFor(() => expect(result.current.list.data).toEqual([meeting]));
  });

  it("offers only departments where the User manages or collaborates", () => {
    const departments = [
      { id: "a", name: "A", role: "department_reader" },
      { id: "b", name: "B", role: "collaborator" },
      { id: "c", name: "C", role: "department_manager" },
    ];
    expect(departmentsThatCanCreate({ departments }).map((department) => department.id)).toEqual(["b", "c"]);
  });
});
