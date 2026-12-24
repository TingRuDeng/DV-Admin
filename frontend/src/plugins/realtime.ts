export interface RealtimeConnection {
  disconnect: () => void;
}

const realtimeConnections = new Map<string, RealtimeConnection>();

export function registerRealtimeConnection(key: string, connection: RealtimeConnection) {
  realtimeConnections.set(key, connection);
}

export function unregisterRealtimeConnection(key: string) {
  realtimeConnections.delete(key);
}

export function getRealtimeConnection(key: string) {
  return realtimeConnections.get(key);
}

export function cleanupRealtimeConnections() {
  realtimeConnections.forEach((connection) => connection.disconnect());
  realtimeConnections.clear();
}
