# meet-flow

A platform that records in-person meetings and turns them into reviewed records for independent
licensed organizations.

## Language

### Access

**Organization**:
An independent licensed customer whose information is never visible to or mixed with any other Organization.
_Avoid_: Tenant, Company, Customer, Client

**Active Organization**:
The single Organization a User is working in at a given moment.
_Avoid_: Current tenant, Workspace, Context

**Department**:
An area inside one Organization that groups people and their work.
_Avoid_: Sector, Secretariat, Area, Unit

**User**:
A person's login identity, which may belong to several Organizations and reveals nothing about them to each other.
_Avoid_: Account, Member, Employee

**Dormant User**:
A User with no usable Membership, who cannot log in until they accept a new Invitation.
_Avoid_: Inactive user, Deleted user

**Membership**:
A User's belonging to one Organization, carrying their name, job title, and Organization-level role there.
_Avoid_: Link, Affiliation, Tenant user

**Department Assignment**:
A Membership's placement in one Department, carrying the role held in that Department.
_Avoid_: Department membership, Allocation

**Platform Admin**:
A nicfilms operator with a separate login who manages Organizations and never holds a Membership.
_Avoid_: Superadmin, Root, Staff

**Organization Contact**:
The person registered in an Organization's contract who may request a new Organization Admin.
_Avoid_: Owner, Sponsor, Account manager

**Audit Record**:
An entry of who performed an action and when, never shared across Organizations.
_Avoid_: Log, History, Trail

**Meeting Organizer**:
The Department Manager or Collaborator responsible for a meeting.
_Avoid_: Owner, Host, Creator

**Confidential Meeting**:
A meeting whose content an Organization Auditor cannot read without explicit authorization.
_Avoid_: Private meeting, Secret meeting

**Recording Notice**:
The text people are told before a meeting is recorded, published by the platform as a default or by an Organization as its own. Each publication is a new immutable version.
_Avoid_: Consent text, Disclaimer, Terms

### Roles

**Organization Admin**:
A Membership role that administers an Organization's structure and people, without implied access to Department content.
_Avoid_: Admin, Owner, Tenant admin

**Organization Auditor**:
A Membership role that reads across the whole Organization and changes nothing.
_Avoid_: Auditor, Global reader

**Department Manager**:
A Department Assignment role that manages the people and work of that Department.
_Avoid_: Manager, Head, Supervisor

**Collaborator**:
A Department Assignment role that takes part in the work of that Department.
_Avoid_: Employee, Contributor, Regular user

**Department Reader**:
A Department Assignment role that reads that Department and changes nothing.
_Avoid_: Reader, Viewer, Guest

### Lifecycle

**Invitation**:
A single-use, expiring offer of access sent to one email address, revocable until accepted.
_Avoid_: Invite link, Access request

**Suspended Membership**:
A Membership temporarily without access that keeps its Department Assignments.
_Avoid_: Blocked user, Disabled user

**Ended Membership**:
A Membership permanently without access, kept only as history.
_Avoid_: Deleted user, Expired user, Removed member

**Suspended Organization**:
An Organization whose people temporarily have no access and whose information is fully preserved.
_Avoid_: Blocked tenant, Disabled company

**Pending Organization**:
An Organization not yet in operation because its first Organization Admin has not accepted their Invitation.
_Avoid_: Draft tenant, Trial

**Admin Vacancy**:
The period in which an Organization has no active Organization Admin.
_Avoid_: Orphaned organization, Adminless tenant

**Admin Recovery Hold**:
The waiting period after an Organization Admin replaces a lost second factor, during which their Organization Admin powers are withheld.
_Avoid_: Cooldown, Admin lock

**Inactive Department**:
A Department with no Department Assignments whose history is preserved.
_Avoid_: Deleted department, Archived department

**Recording Device**:
The device that started a recording and holds its secret, so only it sends audio for that recording.
_Avoid_: Client, Phone, Source

**Segment**:
One start of capture on a recording device, holding numbered chunks that play on their own when joined in order.
_Avoid_: Part, Take, Session

**Audio Chunk**:
A numbered piece of a segment, placed in time from the recording start and stored once, encrypted.
_Avoid_: Fragment, Upload, Packet

**Gap**:
Time between two segments of a recording that is not a pause, computed by the platform and never reported as complete audio.
_Avoid_: Hole, Missing part, Dropout

### Transcription

**Transcript**:
The written form of one meeting's audio as a sequence of turns, automatic until a person marks it as reviewed.
_Avoid_: Transcription (that is the process), Minutes, Text

**Turn**:
One uninterrupted stretch of speech by one voice, with a start and an end on the recording timeline.
_Avoid_: Segment (that is a start of capture), Utterance, Line

**Voice**:
A speaker told apart from the others within one meeting, unidentified until a person says who it is.
_Avoid_: Speaker, Participant (a participant may never speak), Voiceprint
