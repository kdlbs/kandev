/** Translation keys for the text that names one database maintenance operation. */
export type MaintenanceOperationCopy = {
  noticeTitle: string;
  sectionTitle: string;
  sectionDescription: string | null;
};

const GENERAL_COPY: MaintenanceOperationCopy = {
  noticeTitle: "system:maintenance.general.title",
  sectionTitle: "system:maintenance.general.title",
  sectionDescription: null,
};

/** The only operation-specific web copy. A new operation adds one entry here. */
const OPERATION_COPY = new Map<string, MaintenanceOperationCopy>([
  [
    "delivery_cleanup",
    {
      noticeTitle: "system:maintenance.deliveryCleanup.noticeTitle",
      sectionTitle: "system:maintenance.deliveryCleanup.sectionTitle",
      sectionDescription: "system:maintenance.deliveryCleanup.sectionDescription",
    },
  ],
]);

/** Returns the copy for an operation kind, or the general database maintenance copy. */
export function maintenanceOperationCopy(kind: string): MaintenanceOperationCopy {
  return OPERATION_COPY.get(kind) ?? GENERAL_COPY;
}

/** The database settings section that shows the full progress of every operation. */
export const MAINTENANCE_DATABASE_SECTION_HREF =
  "/settings/system/data-storage?tab=database#setting-system-database-cleanup";
