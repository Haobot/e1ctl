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
	
	export class AIStatus {
	    modelDir: string;
	    modelsReady: boolean;
	    missingModels: number;
	    language: string;
	    backend: string;
	    backendName: string;
	    ollamaReady: boolean;
	    deepSeekReady: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AIStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.modelDir = source["modelDir"];
	        this.modelsReady = source["modelsReady"];
	        this.missingModels = source["missingModels"];
	        this.language = source["language"];
	        this.backend = source["backend"];
	        this.backendName = source["backendName"];
	        this.ollamaReady = source["ollamaReady"];
	        this.deepSeekReady = source["deepSeekReady"];
	    }
	}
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
	export class LocalRecording {
	    id: string;
	    title: string;
	    type: string;
	    // Go type: time
	    created: any;
	    durationSec: number;
	    size: number;
	    localPath: string;
	    status: string;
	    timeUncertain: boolean;
	    hasTranscript: boolean;
	    hasSummary: boolean;
	
	    static createFrom(source: any = {}) {
	        return new LocalRecording(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.type = source["type"];
	        this.created = this.convertValues(source["created"], null);
	        this.durationSec = source["durationSec"];
	        this.size = source["size"];
	        this.localPath = source["localPath"];
	        this.status = source["status"];
	        this.timeUncertain = source["timeUncertain"];
	        this.hasTranscript = source["hasTranscript"];
	        this.hasSummary = source["hasSummary"];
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
	export class NoteView {
	    id: string;
	    transcript: string;
	    transcriptLang: string;
	    // Go type: time
	    transcriptAt: any;
	    summary: string;
	    summaryModel: string;
	    // Go type: time
	    summaryAt: any;
	
	    static createFrom(source: any = {}) {
	        return new NoteView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.transcript = source["transcript"];
	        this.transcriptLang = source["transcriptLang"];
	        this.transcriptAt = this.convertValues(source["transcriptAt"], null);
	        this.summary = source["summary"];
	        this.summaryModel = source["summaryModel"];
	        this.summaryAt = this.convertValues(source["summaryAt"], null);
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

