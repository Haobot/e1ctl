export namespace e1 {
	
	export class Device {
	    serial: string;
	    sn: string;
	    model: string;
	    clock: string;
	    battery?: number;
	    charging: boolean;
	    freeBytes?: number;
	    firmware: string;
	    ssid: string;
	    bssid: string;
	    uploaderInstalled: boolean;
	    uploaderRunning: boolean;
	    // Go type: time
	    lastSeen: any;
	
	    static createFrom(source: any = {}) {
	        return new Device(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.serial = source["serial"];
	        this.sn = source["sn"];
	        this.model = source["model"];
	        this.clock = source["clock"];
	        this.battery = source["battery"];
	        this.charging = source["charging"];
	        this.freeBytes = source["freeBytes"];
	        this.firmware = source["firmware"];
	        this.ssid = source["ssid"];
	        this.bssid = source["bssid"];
	        this.uploaderInstalled = source["uploaderInstalled"];
	        this.uploaderRunning = source["uploaderRunning"];
	        this.lastSeen = this.convertValues(source["lastSeen"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Programs {
	    clock: string;
	    clockRunning: boolean;
	    uploader: string;
	    uploaderRunning: boolean;
	    uploaderVersion: string;
	    hook: string;
	
	    static createFrom(source: any = {}) {
	        return new Programs(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.clock = source["clock"];
	        this.clockRunning = source["clockRunning"];
	        this.uploader = source["uploader"];
	        this.uploaderRunning = source["uploaderRunning"];
	        this.uploaderVersion = source["uploaderVersion"];
	        this.hook = source["hook"];
	    }
	}
	export class Recording {
	    recordId: number;
	    id: string;
	    type: string;
	    title: string;
	    // Go type: time
	    created: any;
	    durationSec: number;
	    marks: number[];
	    wavPath: string;
	    mp3Path: string;
	    bssids: string[];
	    timeUncertain: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Recording(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.recordId = source["recordId"];
	        this.id = source["id"];
	        this.type = source["type"];
	        this.title = source["title"];
	        this.created = this.convertValues(source["created"], null);
	        this.durationSec = source["durationSec"];
	        this.marks = source["marks"];
	        this.wavPath = source["wavPath"];
	        this.mp3Path = source["mp3Path"];
	        this.bssids = source["bssids"];
	        this.timeUncertain = source["timeUncertain"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Status {
	    device?: Device;
	    programs?: Programs;
	    recordingCount: number;
	    // Go type: time
	    lastSync?: any;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.device = this.convertValues(source["device"], Device);
	        this.programs = this.convertValues(source["programs"], Programs);
	        this.recordingCount = source["recordingCount"];
	        this.lastSync = this.convertValues(source["lastSync"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace main {
	
	export class AppInfo {
	    version: string;
	    audioDir: string;
	    storePath: string;
	    adbPath: string;
	    timezone: string;
	    device: string;
	
	    static createFrom(source: any = {}) {
	        return new AppInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.audioDir = source["audioDir"];
	        this.storePath = source["storePath"];
	        this.adbPath = source["adbPath"];
	        this.timezone = source["timezone"];
	        this.device = source["device"];
	    }
	}
	export class PullResult {
	    wavPath: string;
	    mp3Path: string;
	
	    static createFrom(source: any = {}) {
	        return new PullResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.wavPath = source["wavPath"];
	        this.mp3Path = source["mp3Path"];
	    }
	}

}

export namespace store {
	
	export class Recording {
	    ID: string;
	    Serial: string;
	    WavPath: string;
	    Title: string;
	    Type: string;
	    // Go type: time
	    Created: any;
	    DurationSec: number;
	    Size: number;
	    LocalPath: string;
	    TimeUncertain: boolean;
	    Status: string;
	    // Go type: time
	    FirstSeen: any;
	    // Go type: time
	    Updated: any;
	
	    static createFrom(source: any = {}) {
	        return new Recording(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ID = source["ID"];
	        this.Serial = source["Serial"];
	        this.WavPath = source["WavPath"];
	        this.Title = source["Title"];
	        this.Type = source["Type"];
	        this.Created = this.convertValues(source["Created"], null);
	        this.DurationSec = source["DurationSec"];
	        this.Size = source["Size"];
	        this.LocalPath = source["LocalPath"];
	        this.TimeUncertain = source["TimeUncertain"];
	        this.Status = source["Status"];
	        this.FirstSeen = this.convertValues(source["FirstSeen"], null);
	        this.Updated = this.convertValues(source["Updated"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace sync {
	
	export class Summary {
	    added: number;
	    copied: number;
	    skipped?: string[];
	    failed?: string[];
	    before: number;
	    stillRecording: number;
	    tooShort: number;
	    plan?: string[];
	
	    static createFrom(source: any = {}) {
	        return new Summary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.added = source["added"];
	        this.copied = source["copied"];
	        this.skipped = source["skipped"];
	        this.failed = source["failed"];
	        this.before = source["before"];
	        this.stillRecording = source["stillRecording"];
	        this.tooShort = source["tooShort"];
	        this.plan = source["plan"];
	    }
	}

}

