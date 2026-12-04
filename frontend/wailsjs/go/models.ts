export namespace approval {
	
	export class ApprovalRequest {
	    id: string;
	    session_id: string;
	    host_alias: string;
	    command: string;
	    reason: string;
	    matched_rule: string;
	    // Go type: time
	    created_at: any;
	    // Go type: time
	    expires_at: any;
	    timeout_sec: number;
	
	    static createFrom(source: any = {}) {
	        return new ApprovalRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.session_id = source["session_id"];
	        this.host_alias = source["host_alias"];
	        this.command = source["command"];
	        this.reason = source["reason"];
	        this.matched_rule = source["matched_rule"];
	        this.created_at = this.convertValues(source["created_at"], null);
	        this.expires_at = this.convertValues(source["expires_at"], null);
	        this.timeout_sec = source["timeout_sec"];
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

export namespace audit {
	
	export class CommandLog {
	    id: string;
	    session_id: string;
	    seq: number;
	    command: string;
	    effective_command: string;
	    reason: string;
	    matched_rule: string;
	    decision: string;
	    reject_note: string;
	    exit_code: number;
	    stdout: string;
	    stderr: string;
	    duration_ms: number;
	    // Go type: time
	    created_at: any;
	
	    static createFrom(source: any = {}) {
	        return new CommandLog(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.session_id = source["session_id"];
	        this.seq = source["seq"];
	        this.command = source["command"];
	        this.effective_command = source["effective_command"];
	        this.reason = source["reason"];
	        this.matched_rule = source["matched_rule"];
	        this.decision = source["decision"];
	        this.reject_note = source["reject_note"];
	        this.exit_code = source["exit_code"];
	        this.stdout = source["stdout"];
	        this.stderr = source["stderr"];
	        this.duration_ms = source["duration_ms"];
	        this.created_at = this.convertValues(source["created_at"], null);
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
	export class Host {
	    id: string;
	    alias: string;
	    group_name: string;
	    host: string;
	    port: number;
	    username: string;
	    auth_type: string;
	    has_secret: boolean;
	    has_passphrase: boolean;
	    default_policy_id: string;
	    // Go type: time
	    created_at: any;
	    // Go type: time
	    updated_at: any;
	
	    static createFrom(source: any = {}) {
	        return new Host(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.alias = source["alias"];
	        this.group_name = source["group_name"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.username = source["username"];
	        this.auth_type = source["auth_type"];
	        this.has_secret = source["has_secret"];
	        this.has_passphrase = source["has_passphrase"];
	        this.default_policy_id = source["default_policy_id"];
	        this.created_at = this.convertValues(source["created_at"], null);
	        this.updated_at = this.convertValues(source["updated_at"], null);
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
	export class PolicyProfile {
	    id: string;
	    name: string;
	    strict_readonly: boolean;
	    auto_allow_all: boolean;
	    approval_timeout_sec: number;
	    // Go type: time
	    created_at: any;
	
	    static createFrom(source: any = {}) {
	        return new PolicyProfile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.strict_readonly = source["strict_readonly"];
	        this.auto_allow_all = source["auto_allow_all"];
	        this.approval_timeout_sec = source["approval_timeout_sec"];
	        this.created_at = this.convertValues(source["created_at"], null);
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
	export class PolicyRule {
	    id: string;
	    profile_id: string;
	    level: string;
	    match_type: string;
	    pattern: string;
	    description: string;
	    enabled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PolicyRule(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.profile_id = source["profile_id"];
	        this.level = source["level"];
	        this.match_type = source["match_type"];
	        this.pattern = source["pattern"];
	        this.description = source["description"];
	        this.enabled = source["enabled"];
	    }
	}
	export class Session {
	    id: string;
	    host_id: string;
	    host_alias: string;
	    token_hash: string;
	    policy_profile_id: string;
	    policy_name: string;
	    status: string;
	    command_count: number;
	    blocked_count: number;
	    // Go type: time
	    created_at: any;
	    // Go type: time
	    activated_at?: any;
	    // Go type: time
	    ended_at?: any;
	    // Go type: time
	    expires_at: any;
	
	    static createFrom(source: any = {}) {
	        return new Session(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.host_id = source["host_id"];
	        this.host_alias = source["host_alias"];
	        this.token_hash = source["token_hash"];
	        this.policy_profile_id = source["policy_profile_id"];
	        this.policy_name = source["policy_name"];
	        this.status = source["status"];
	        this.command_count = source["command_count"];
	        this.blocked_count = source["blocked_count"];
	        this.created_at = this.convertValues(source["created_at"], null);
	        this.activated_at = this.convertValues(source["activated_at"], null);
	        this.ended_at = this.convertValues(source["ended_at"], null);
	        this.expires_at = this.convertValues(source["expires_at"], null);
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
	
	export class MCPInfo {
	    running: boolean;
	    port: number;
	    data_dir: string;
	    config_path: string;
	    endpoint_url: string;
	    error: string;
	    warning: string;
	    db_path: string;
	    antigravity_config: string;
	    cursor_config: string;
	    claude_code_command: string;
	    auto_install_prompt: string;
	    connect_usage_prompt: string;
	
	    static createFrom(source: any = {}) {
	        return new MCPInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.running = source["running"];
	        this.port = source["port"];
	        this.data_dir = source["data_dir"];
	        this.config_path = source["config_path"];
	        this.endpoint_url = source["endpoint_url"];
	        this.error = source["error"];
	        this.warning = source["warning"];
	        this.db_path = source["db_path"];
	        this.antigravity_config = source["antigravity_config"];
	        this.cursor_config = source["cursor_config"];
	        this.claude_code_command = source["claude_code_command"];
	        this.auto_install_prompt = source["auto_install_prompt"];
	        this.connect_usage_prompt = source["connect_usage_prompt"];
	    }
	}
	export class SaveHostRequest {
	    id: string;
	    alias: string;
	    group_name: string;
	    host: string;
	    port: number;
	    username: string;
	    auth_type: string;
	    secret: string;
	    passphrase: string;
	    default_policy_id: string;
	
	    static createFrom(source: any = {}) {
	        return new SaveHostRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.alias = source["alias"];
	        this.group_name = source["group_name"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.username = source["username"];
	        this.auth_type = source["auth_type"];
	        this.secret = source["secret"];
	        this.passphrase = source["passphrase"];
	        this.default_policy_id = source["default_policy_id"];
	    }
	}

}

export namespace policy {
	
	export class Result {
	    level: string;
	    matched_rule: string;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.level = source["level"];
	        this.matched_rule = source["matched_rule"];
	        this.reason = source["reason"];
	    }
	}

}

export namespace sshclient {
	
	export class ActiveSession {
	    session_id: string;
	    host_id: string;
	    host_alias: string;
	    policy_profile_id: string;
	    policy_name: string;
	    strict_readonly: boolean;
	    auto_allow_all: boolean;
	    approval_timeout: number;
	    // Go type: time
	    created_at: any;
	    // Go type: time
	    expires_at: any;
	    command_count: number;
	
	    static createFrom(source: any = {}) {
	        return new ActiveSession(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.session_id = source["session_id"];
	        this.host_id = source["host_id"];
	        this.host_alias = source["host_alias"];
	        this.policy_profile_id = source["policy_profile_id"];
	        this.policy_name = source["policy_name"];
	        this.strict_readonly = source["strict_readonly"];
	        this.auto_allow_all = source["auto_allow_all"];
	        this.approval_timeout = source["approval_timeout"];
	        this.created_at = this.convertValues(source["created_at"], null);
	        this.expires_at = this.convertValues(source["expires_at"], null);
	        this.command_count = source["command_count"];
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

export namespace ticket {
	
	export class IssuedTicket {
	    token: string;
	    token_hash: string;
	    host_id: string;
	    host_alias: string;
	    policy_profile_id: string;
	    policy_name: string;
	    // Go type: time
	    created_at: any;
	    // Go type: time
	    expires_at: any;
	    session_ttl_sec: number;
	
	    static createFrom(source: any = {}) {
	        return new IssuedTicket(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.token = source["token"];
	        this.token_hash = source["token_hash"];
	        this.host_id = source["host_id"];
	        this.host_alias = source["host_alias"];
	        this.policy_profile_id = source["policy_profile_id"];
	        this.policy_name = source["policy_name"];
	        this.created_at = this.convertValues(source["created_at"], null);
	        this.expires_at = this.convertValues(source["expires_at"], null);
	        this.session_ttl_sec = source["session_ttl_sec"];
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

