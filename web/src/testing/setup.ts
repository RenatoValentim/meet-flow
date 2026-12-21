import { IDBKeyRange } from "fake-indexeddb";
import { Blob as NodeBlob } from "node:buffer";
import { webcrypto } from "node:crypto";

Object.defineProperty(globalThis, "Blob", { value: NodeBlob, configurable: true, writable: true });
Object.defineProperty(globalThis, "crypto", { value: webcrypto, configurable: true });

Object.defineProperty(globalThis, "IDBKeyRange", { value: IDBKeyRange, configurable: true });
