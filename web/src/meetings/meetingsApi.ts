export type MeetingStatus = "scheduled" | "recording" | "paused" | "uploading" | "recorded" | "cancelled";
export type AudioState = "available" | "expired" | "discarded";

export interface RecordingGap {
  start_ms: number;
  end_ms: number;
}

export interface Meeting {
  id: string;
  department_id: string;
  title: string;
  agenda: string;
  scheduled_at: string | null;
  time_zone: string;
  status: MeetingStatus;
  confidential: boolean;
  audio_state: AudioState | null;
  audio_expires_at: string | null;
  /** Present, and true, only on a meeting read by a person who may discard its audio now. */
  can_discard_audio?: boolean;
  recording_deadline?: string;
  recording?: { duration_ms: number; complete: boolean; gaps: RecordingGap[] };
}

export interface ProfileDepartment {
  id: string;
  name: string;
  role: string;
}

export interface Profile {
  departments: ProfileDepartment[];
}

export const meetingsKey = (organizationId: string) => ["meetings", organizationId] as const;
export const meetingKey = (organizationId: string, meetingId: string) => ["meetings", organizationId, meetingId] as const;
export const profileKey = (organizationId: string) => ["profile", organizationId] as const;

const organizerRoles: readonly string[] = ["department_manager", "collaborator"];

export function departmentsThatCanCreate(profile: Profile): ProfileDepartment[] {
  return profile.departments.filter((department) => organizerRoles.includes(department.role));
}

/** A person invited to a meeting: a colleague (`internal`) or a guest. */
export interface Participant {
  id: string;
  internal: boolean;
  membership_id?: string;
  name?: string;
  role?: string;
}

export interface ParticipantList {
  participants: Participant[];
}
