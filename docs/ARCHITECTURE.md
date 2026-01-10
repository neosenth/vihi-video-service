# VIHI Backend Architecture

## System Overview

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                              CLIENT APPLICATIONS                             │
│  ┌──────────────┐  ┌──────────────┐  ┌──────────────┐  ┌──────────────┐   │
│  │ Mobile App   │  │   Web App    │  │  Desktop App │  │  3rd Party   │   │
│  │  (Flutter)   │  │  (React)     │  │              │  │  Clients     │   │
│  └──────────────┘  └──────────────┘  └──────────────┘  └──────────────┘   │
└─────────────────────────────────────────────────────────────────────────────┘
         │                  │                   │                  │
         │   REST/Connect/gRPC/gRPC-Web (Multiple Protocol Support) │
         └──────────────────┴───────────────────┴──────────────────┘
                                      │
                                      ▼
┌─────────────────────────────────────────────────────────────────────────────┐
│                          API GATEWAY (Port 8080)                             │
│                     Dynamic Service Discovery & Routing                      │
├─────────────────────────────────────────────────────────────────────────────┤
│  ┌───────────────────────────────────────────────────────────────────┐     │
│  │                    MIDDLEWARE CHAIN (Ordered)                      │     │
│  ├───────────────────────────────────────────────────────────────────┤     │
│  │ 1. CORS Handler                                                    │     │
│  │    └─> Enable cross-origin requests                               │     │
│  ├───────────────────────────────────────────────────────────────────┤     │
│  │ 2. Authentication Middleware                                       │     │
│  │    ├─> Check if endpoint is public                                │     │
│  │    │   • /user.v1.UserService/Authenticate                        │     │
│  │    │   • /user.v1.UserService/CreateUser                          │     │
│  │    │   • /user.v1.UserService/SendPhoneLoginOTP                   │     │
│  │    │   • /user.v1.UserService/VerifyPhoneLoginOTP                 │     │
│  │    │   • /user.v1.UserService/GoogleAuth                          │     │
│  │    │   • /health                                                  │     │
│  │    ├─> Extract Bearer token from Authorization header             │     │
│  │    ├─> Validate token via User Service                            │     │
│  │    │   (HTTP POST to /user.v1.UserService/ValidateToken)          │     │
│  │    └─> Add user_id to request context                             │     │
│  ├───────────────────────────────────────────────────────────────────┤     │
│  │ 3. Rate Limiting Middleware (Redis-based)                          │     │
│  │    ├─> Identifier: user_id (if authenticated) or IP address       │     │
│  │    ├─> Per-Minute Limit: 60 requests/min (configurable)           │     │
│  │    ├─> Per-Hour Limit: 1000 requests/hour (configurable)          │     │
│  │    ├─> Redis Keys:                                                 │     │
│  │    │   • ratelimit:min:{identifier} (TTL: 1 minute)               │     │
│  │    │   • ratelimit:hour:{identifier} (TTL: 1 hour)                │     │
│  │    └─> Response Headers:                                          │     │
│  │        • X-RateLimit-Limit-Minute                                 │     │
│  │        • X-RateLimit-Remaining-Minute                             │     │
│  │        • X-RateLimit-Limit-Hour                                   │     │
│  │        • X-RateLimit-Remaining-Hour                               │     │
│  ├───────────────────────────────────────────────────────────────────┤     │
│  │ 4. Circuit Breaker Middleware                                      │     │
│  │    ├─> States: CLOSED → OPEN → HALF_OPEN → CLOSED                │     │
│  │    ├─> Failure Threshold: 5 consecutive 5xx errors                │     │
│  │    ├─> Timeout: 30 seconds before retry                           │     │
│  │    ├─> Half-Open: Allow 3 test requests                           │     │
│  │    └─> Per-service circuit breaker tracking                       │     │
│  └───────────────────────────────────────────────────────────────────┘     │
│                                                                              │
│  ┌───────────────────────────────────────────────────────────────────┐     │
│  │              Vanguard Transcoder (ConnectRPC)                      │     │
│  ├───────────────────────────────────────────────────────────────────┤     │
│  │ • Dynamic Service Discovery via gRPC Reflection                    │     │
│  │ • Protocol Transcoding (REST ↔ Connect ↔ gRPC ↔ gRPC-Web)        │     │
│  │ • Auto-routing based on service discovery                          │     │
│  │ • No code changes needed when adding new services                  │     │
│  └───────────────────────────────────────────────────────────────────┘     │
└─────────────────────────────────────────────────────────────────────────────┘
                                      │
                     Service URL Discovery from env vars:
                     • SERVICE_URL_USER=localhost:8081
                     • SERVICE_URL_VIDEO=localhost:8082
                     • SERVICE_URL_FEED=localhost:8084
                     • SERVICE_URL_INTERACTION=localhost:8083
                     • SERVICE_URL_MEDIA=localhost:8085
                                      │
         ┌────────────────────────────┼────────────────────────────┐
         │                            │                            │
         ▼                            ▼                            ▼
┌──────────────────┐      ┌──────────────────┐       ┌──────────────────┐
│  USER SERVICE    │      │  VIDEO SERVICE   │       │  FEED SERVICE    │
│  (Port 8081)     │      │  (Port 8082)     │       │  (Port 8084)     │
│  ✅ IMPLEMENTED  │      │  ❌ NOT IMPL.    │       │  ❌ NOT IMPL.    │
└──────────────────┘      └──────────────────┘       └──────────────────┘
         │                            │                            │
         ▼                            ▼                            ▼
┌──────────────────┐      ┌──────────────────┐       ┌──────────────────┐
│INTERACTION SVC   │      │   MEDIA SERVICE  │       │  Other Services  │
│  (Port 8083)     │      │  (Port 8085)     │       │  (As Needed)     │
│  ❌ NOT IMPL.    │      │  ❌ NOT IMPL.    │       │  ❌ NOT IMPL.    │
└──────────────────┘      └──────────────────┘       └──────────────────┘


## Detailed User Service Architecture (Port 8081)

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                         USER SERVICE (Port 8081)                             │
│                      Multi-Provider Authentication Service                   │
├─────────────────────────────────────────────────────────────────────────────┤
│  ┌───────────────────────────────────────────────────────────────────┐     │
│  │                    INTERCEPTORS (Middleware)                       │     │
│  ├───────────────────────────────────────────────────────────────────┤     │
│  │ 1. Trace Interceptor                                               │     │
│  │    └─> Add request tracing & logging                              │     │
│  ├───────────────────────────────────────────────────────────────────┤     │
│  │ 2. Rate Limit Interceptor                                          │     │
│  │    └─> Service-level rate limiting (Redis)                        │     │
│  ├───────────────────────────────────────────────────────────────────┤     │
│  │ 3. Error Interceptor                                               │     │
│  │    └─> Convert errors to Connect RPC error codes                  │     │
│  └───────────────────────────────────────────────────────────────────┘     │
│                                                                              │
│  ┌───────────────────────────────────────────────────────────────────┐     │
│  │                    HANDLER LAYER (Transport)                       │     │
│  │              Implements UserServiceHandler interface               │     │
│  ├───────────────────────────────────────────────────────────────────┤     │
│  │ Authentication Handlers:                                           │     │
│  │  • CreateUser          → Email/Password registration              │     │
│  │  • Authenticate        → Email/Password login                     │     │
│  │  • SendPhoneLoginOTP   → Send OTP to phone                        │     │
│  │  • VerifyPhoneLoginOTP → Verify OTP & login/register              │     │
│  │  • GoogleAuth          → Mobile Google login (ID token)           │     │
│  │  • GetGoogleAuthURL    → Get OAuth URL for web                    │     │
│  │  • GoogleAuthCallback  → Web OAuth callback handler               │     │
│  │  • RefreshToken        → Renew access token                       │     │
│  │  • ValidateToken       → Check token validity                     │     │
│  │  • Logout              → Invalidate session                       │     │
│  │                                                                     │     │
│  │ User Management Handlers:                                          │     │
│  │  • GetUser             → Fetch user by ID                         │     │
│  │  • UpdateUser          → Update profile                           │     │
│  │  • DeleteUser          → Delete account                           │     │
│  │  • ListUsers           → Paginated user list                      │     │
│  │  • UpdateUsername      → Change username (w/ restrictions)        │     │
│  │                                                                     │     │
│  │ Social Handlers:                                                   │     │
│  │  • FollowUser          → Follow another user                      │     │
│  │  • UnfollowUser        → Unfollow user                            │     │
│  │  • GetFollowers        → Get followers list                       │     │
│  │  • GetFollowing        → Get following list                       │     │
│  │                                                                     │     │
│  │ Account Linking:                                                   │     │
│  │  • LinkGoogleAccount   → Link Google to existing account          │     │
│  │  • LinkPhoneNumber     → Link phone to existing account           │     │
│  │                                                                     │     │
│  │ Session Management:                                                │     │
│  │  • GetActiveSessions   → List all user sessions                   │     │
│  │  • RevokeSession       → Terminate specific session               │     │
│  │                                                                     │     │
│  │ OTP Management:                                                    │     │
│  │  • SendOTP             → Send verification OTP                    │     │
│  │  • VerifyOTP           → Verify OTP code                          │     │
│  └───────────────────────────────────────────────────────────────────┘     │
│                                      │                                       │
│                                      ▼                                       │
│  ┌───────────────────────────────────────────────────────────────────┐     │
│  │                    SERVICE LAYER (Business Logic)                  │     │
│  ├───────────────────────────────────────────────────────────────────┤     │
│  │ • User CRUD operations                                             │     │
│  │ • Authentication flows (Phone/Google/Email)                        │     │
│  │ • Token generation & validation (JWT)                              │     │
│  │ • Session management (max 5 sessions per user)                     │     │
│  │ • Username generation (adjective_noun_number)                      │     │
│  │ • Username change rules (1st free, then 30-day cooldown)           │     │
│  │ • Follow/Unfollow logic                                            │     │
│  │ • OTP generation & verification                                    │     │
│  │ • Account linking (Google/Phone)                                   │     │
│  └───────────────────────────────────────────────────────────────────┘     │
│                                      │                                       │
│         ┌────────────────────────────┼────────────────────────────┐         │
│         │                            │                            │         │
│         ▼                            ▼                            ▼         │
│  ┌─────────────┐             ┌─────────────┐            ┌─────────────┐   │
│  │  PACKAGES   │             │ EXTERNAL    │            │ REPOSITORY  │   │
│  │  (pkg/)     │             │ SERVICES    │            │ (Data)      │   │
│  ├─────────────┤             ├─────────────┤            ├─────────────┤   │
│  │ • JWT Mgr   │             │ • Google    │            │ User Repo   │   │
│  │ • Password  │             │   OAuth     │            │ Session     │   │
│  │   Hash      │             │ • Kafka     │            │ Follow      │   │
│  │ • OTP Gen   │             │   Publisher │            │ OTP         │   │
│  │ • Username  │             │             │            │ PhoneOTP    │   │
│  │   Gen       │             └─────────────┘            └─────────────┘   │
│  └─────────────┘                    │                           │          │
└─────────────────────────────────────┼───────────────────────────┼──────────┘
                                      │                           │
                                      ▼                           ▼
         ┌────────────────────────────────────────┐    ┌──────────────────┐
         │       EXTERNAL DEPENDENCIES             │    │   POSTGRESQL     │
         ├────────────────────────────────────────┤    │   DATABASE       │
         │  ┌──────────────┐  ┌──────────────┐   │    ├──────────────────┤
         │  │    KAFKA     │  │    REDIS     │   │    │ Tables:          │
         │  │  (Messages)  │  │   (Cache)    │   │    │ • users          │
         │  ├──────────────┤  ├──────────────┤   │    │ • sessions       │
         │  │ Topics:      │  │ Uses:        │   │    │ • follows        │
         │  │ • sms-notif  │  │ • Sessions   │   │    │ • otps           │
         │  │ • email-notif│  │ • Rate Limit │   │    │ • phone_otps     │
         │  └──────────────┘  │ • OTP cache  │   │    └──────────────────┘
         │                    └──────────────┘   │
         └────────────────────────────────────────┘
                             │
                             ▼
              ┌──────────────────────────┐
              │  COMMUNICATION SERVICE   │
              │  (vihi-comms-service)    │
              ├──────────────────────────┤
              │ Consumes from Kafka:     │
              │ • sms-notifications      │
              │ • email-notifications    │
              │                          │
              │ Sends via:               │
              │ • Twilio (SMS)           │
              │ • SendGrid (Email)       │
              └──────────────────────────┘


## Authentication Flows

### 1. Phone OTP Login Flow (Auto-Registration)

```
┌─────────┐                ┌─────────┐              ┌──────────┐         ┌────────┐
│ Client  │                │ Gateway │              │   User   │         │ Comms  │
│         │                │         │              │ Service  │         │Service │
└────┬────┘                └────┬────┘              └────┬─────┘         └───┬────┘
     │                          │                        │                   │
     │ POST /SendPhoneLoginOTP  │                        │                   │
     ├─────────────────────────>│  Rate Limit Check      │                   │
     │ {"phone": "+91..."}      ├───────────────────────>│                   │
     │                          │                        │                   │
     │                          │                        │ Generate 6-digit  │
     │                          │                        │ OTP (123456)      │
     │                          │                        │ Store in DB       │
     │                          │                        │ (expires: 10min)  │
     │                          │                        │                   │
     │                          │                        │ Publish to Kafka  │
     │                          │                        ├──────────────────>│
     │                          │                        │ topic: sms-notif  │
     │<─────────────────────────┴────────────────────────┤                   │
     │ {"success": true}        │                        │   Send SMS via    │
     │                          │                        │   Twilio/Other    │
     │                                                    │                   │
     │                                                                        │
     │ [User receives SMS: "Your OTP is 123456"]                             │
     │                                                                        │
     │ POST /VerifyPhoneLoginOTP                          │                   │
     ├─────────────────────────>│                        │                   │
     │ {                        │                        │                   │
     │   "phone": "+91...",     ├───────────────────────>│                   │
     │   "code": "123456",      │                        │ Verify OTP        │
     │   "deviceId": "...",     │                        │ Check attempts    │
     │   "deviceName": "..."    │                        │ (max 5)           │
     │ }                        │                        │                   │
     │                          │                        │ User exists?      │
     │                          │                        │ ├─ YES: Login     │
     │                          │                        │ └─ NO: Create     │
     │                          │                        │    • Gen username │
     │                          │                        │    • Save to DB   │
     │                          │                        │                   │
     │                          │                        │ Generate JWT      │
     │                          │                        │ • Access Token    │
     │                          │                        │ • Refresh Token   │
     │                          │                        │                   │
     │                          │                        │ Create Session    │
     │                          │                        │ (limit: 5/user)   │
     │<─────────────────────────┴────────────────────────┤                   │
     │ {                        │                        │                   │
     │   "user": {...},         │                        │                   │
     │   "accessToken": "...",  │                        │                   │
     │   "refreshToken": "...", │                        │                   │
     │   "expiresAt": 1234567,  │                        │                   │
     │   "isNewUser": true      │                        │                   │
     │ }                        │                        │                   │
```

### 2. Google OAuth Flow (Mobile - ID Token)

```
┌─────────┐                ┌─────────┐              ┌──────────┐         ┌────────┐
│ Client  │                │ Gateway │              │   User   │         │ Google │
│         │                │         │              │ Service  │         │        │
└────┬────┘                └────┬────┘              └────┬─────┘         └───┬────┘
     │                          │                        │                   │
     │ Sign in with Google      │                        │                   │
     ├──────────────────────────┼────────────────────────┼──────────────────>│
     │                          │                        │                   │
     │<─────────────────────────┼────────────────────────┼───────────────────┤
     │ ID Token                 │                        │                   │
     │                          │                        │                   │
     │ POST /GoogleAuth         │                        │                   │
     ├─────────────────────────>│                        │                   │
     │ {                        ├───────────────────────>│                   │
     │   "idToken": "...",      │                        │ Verify ID Token   │
     │   "deviceId": "...",     │                        ├──────────────────>│
     │   "deviceName": "..."    │                        │                   │
     │ }                        │                        │<──────────────────┤
     │                          │                        │ Claims (sub,      │
     │                          │                        │ email, verified)  │
     │                          │                        │                   │
     │                          │                        │ Check GoogleID    │
     │                          │                        │ in DB             │
     │                          │                        │ ├─ Exists: Login  │
     │                          │                        │ └─ Not exists:    │
     │                          │                        │    Check email    │
     │                          │                        │    ├─ Link exist  │
     │                          │                        │    └─ Create new  │
     │                          │                        │                   │
     │                          │                        │ Generate Tokens   │
     │                          │                        │ Create Session    │
     │<─────────────────────────┴────────────────────────┤                   │
     │ {                        │                        │                   │
     │   "user": {...},         │                        │                   │
     │   "accessToken": "...",  │                        │                   │
     │   "refreshToken": "...", │                        │                   │
     │   "isNewUser": false     │                        │                   │
     │ }                        │                        │                   │
```

### 3. Google OAuth Flow (Web - Authorization Code)

```
┌─────────┐                ┌─────────┐              ┌──────────┐         ┌────────┐
│  Web    │                │ Gateway │              │   User   │         │ Google │
│ Client  │                │         │              │ Service  │         │        │
└────┬────┘                └────┬────┘              └────┬─────┘         └───┬────┘
     │                          │                        │                   │
     │ GET /GetGoogleAuthURL    │                        │                   │
     ├─────────────────────────>│                        │                   │
     │ {                        ├───────────────────────>│                   │
     │   "redirectUri": "...",  │                        │ Generate OAuth    │
     │   "state": "random123"   │                        │ URL with state    │
     │ }                        │                        │                   │
     │<─────────────────────────┴────────────────────────┤                   │
     │ {"authUrl": "https://accounts.google.com/..."}    │                   │
     │                          │                        │                   │
     │ Redirect to authUrl      │                        │                   │
     ├──────────────────────────┼────────────────────────┼──────────────────>│
     │                          │                        │                   │
     │ [User logs in & consents]│                        │                   │
     │                          │                        │                   │
     │<─────────────────────────┼────────────────────────┼───────────────────┤
     │ Redirect to redirectUri  │                        │                   │
     │ ?code=AUTH_CODE&state=...│                        │                   │
     │                          │                        │                   │
     │ POST /GoogleAuthCallback │                        │                   │
     ├─────────────────────────>│                        │                   │
     │ {                        ├───────────────────────>│                   │
     │   "code": "AUTH_CODE",   │                        │ Exchange code     │
     │   "state": "random123",  │                        │ for tokens        │
     │   "redirectUri": "...",  │                        ├──────────────────>│
     │   "deviceId": "...",     │                        │                   │
     │   "deviceName": "..."    │                        │<──────────────────┤
     │ }                        │                        │ Access Token +    │
     │                          │                        │ ID Token          │
     │                          │                        │                   │
     │                          │                        │ Verify ID Token   │
     │                          │                        │ Create/Login User │
     │                          │                        │ Generate JWT      │
     │<─────────────────────────┴────────────────────────┤                   │
     │ {                        │                        │                   │
     │   "user": {...},         │                        │                   │
     │   "accessToken": "...",  │                        │                   │
     │   "refreshToken": "..."  │                        │                   │
     │ }                        │                        │                   │
```


## Data Flow & Service Communication

### Request Flow (Protected Endpoint)

```
1. Client sends request with Bearer token
   ↓
2. Gateway - CORS middleware
   ↓
3. Gateway - Auth middleware
   • Extract token from Authorization header
   • Call User Service ValidateToken
   • Get user_id from response
   • Add user_id to context
   ↓
4. Gateway - Rate Limit middleware
   • Check Redis counter for user:{user_id}
   • Increment counter
   • Return 429 if exceeded
   ↓
5. Gateway - Circuit Breaker middleware
   • Check circuit state for target service
   • Allow/Block request based on state
   ↓
6. Gateway - Vanguard Transcoder
   • Discover service via reflection
   • Transcode protocol if needed
   • Route to backend service
   ↓
7. Backend Service (e.g., User Service)
   • Trace Interceptor
   • Rate Limit Interceptor (service-level)
   • Error Interceptor
   • Handler Layer
   • Service Layer
   • Repository Layer
   ↓
8. Response flows back through chain
```

### Session Management Flow

```
┌────────────────────────────────────────────────────────┐
│               Session Lifecycle                         │
├────────────────────────────────────────────────────────┤
│                                                         │
│ 1. User logs in (Phone/Google/Email)                   │
│    ↓                                                    │
│ 2. Generate JWT tokens                                 │
│    • Access Token (15 min expiry)                      │
│    • Refresh Token (7 days expiry)                     │
│    ↓                                                    │
│ 3. Check session limit (5 per user)                    │
│    • If ≥5: Delete oldest session                      │
│    ↓                                                    │
│ 4. Create session record                               │
│    • session_id                                         │
│    • user_id                                            │
│    • access_token (⚠️ ISSUE: Should not store)         │
│    • refresh_token                                      │
│    • device_id                                          │
│    • device_name                                        │
│    • ip_address                                         │
│    • user_agent                                         │
│    • expires_at                                         │
│    ↓                                                    │
│ 5. Return tokens to client                             │
│                                                         │
│ 6. Client uses access token (stored in DB)             │
│    • On each request, gateway validates token          │
│    • ⚠️ ISSUE: Validates via JWT + DB lookup           │
│    • Should only validate JWT signature                │
│    ↓                                                    │
│ 7. Access token expires (15 min)                       │
│    ↓                                                    │
│ 8. Client sends refresh token                          │
│    • Validate refresh token                            │
│    • Check session exists in DB                        │
│    • Generate new access + refresh tokens              │
│    • Update session record                             │
│    ↓                                                    │
│ 9. User logs out                                       │
│    • Delete session by refresh token                   │
│                                                         │
│ 10. Session management                                 │
│     • GetActiveSessions: List all sessions             │
│     • RevokeSession: Delete specific session           │
│     • Auto-cleanup: Remove oldest when limit reached   │
└────────────────────────────────────────────────────────┘
```


## Technology Stack Summary

| Component | Technology | Purpose |
|-----------|-----------|---------|
| **Gateway** | Go + ConnectRPC Vanguard | API Gateway, Protocol Transcoding |
| **Services** | Go + ConnectRPC | Microservices |
| **Proto** | Protocol Buffers v3 | API Definitions |
| **Code Gen** | Buf + protoc-gen-go + protoc-gen-connect-go | Generate Go/Dart clients |
| **Database** | PostgreSQL | Primary data store |
| **Cache** | Redis | Rate limiting, sessions, OTP |
| **Message Queue** | Kafka | Async communication (OTP) |
| **Auth** | JWT (HMAC-SHA256) | Authentication tokens |
| **Password** | BCrypt | Password hashing |


## Proto Registry & Code Generation

```
┌───────────────────────────────────────────────────────────────┐
│                  vihi-proto-registry                           │
│                 (Central Source of Truth)                      │
├───────────────────────────────────────────────────────────────┤
│  proto/                                                        │
│  ├── common/v1/                                                │
│  │   ├── errors.proto       (Error, ErrorCode)                │
│  │   ├── pagination.proto   (PaginationRequest/Response)      │
│  │   └── status.proto                                         │
│  ├── user/v1/                                                  │
│  │   └── user.proto         (UserService + 27 RPCs)           │
│  ├── video/v1/                                                 │
│  │   └── video.proto        (VideoService - NOT IMPL.)        │
│  ├── feed/v1/                                                  │
│  │   └── feed.proto         (FeedService - NOT IMPL.)         │
│  ├── interaction/v1/                                           │
│  │   └── interaction.proto  (InteractionService - NOT IMPL.)  │
│  └── media/v1/                                                 │
│      └── media.proto        (MediaService - NOT IMPL.)        │
│                                                                │
│  buf.yaml                   (Buf configuration)                │
│  buf.gen.yaml               (Code generation config)           │
└───────────────────────────────────────────────────────────────┘
                              │
                              │ buf generate
                              │
                ┌─────────────┴─────────────┐
                │                           │
                ▼                           ▼
    ┌──────────────────┐        ┌──────────────────┐
    │  vihi-gen-go     │        │  vihi-gen-dart   │
    │  (Go SDK)        │        │  (Dart/Flutter)  │
    ├──────────────────┤        ├──────────────────┤
    │ • *.pb.go        │        │ • *.pb.dart      │
    │ • *.connect.go   │        │ • *.pbgrpc.dart  │
    │                  │        │                  │
    │ Used by:         │        │ Used by:         │
    │ • user-service   │        │ • Mobile app     │
    │ • gateway        │        │ • Web app        │
    │ • video-service  │        │                  │
    │ • Other services │        │                  │
    └──────────────────┘        └──────────────────┘
```


## Critical Issues Found

### 🔴 High Priority

1. **Gateway Not Using Generated Client** (`vihi-gateway/internal/client/user_service.go:24`)
   - Manually crafting HTTP requests instead of using Connect RPC client
   - Should use: `userv1connect.NewUserServiceClient()`

2. **Missing video_url Field** (`vihi-proto-registry/proto/video/v1/video.proto:25`)
   - Video message has no URL field for streaming
   - Clients cannot access video files

3. **Access Token Stored in Database** (`vihi-user-service/internal/service/user.go:168`)
   - JWTs should be stateless
   - Storing access tokens defeats their purpose
   - Adds unnecessary DB lookups on every request

4. **Missing Service Implementations**
   - VideoService - NOT IMPLEMENTED
   - FeedService - NOT IMPLEMENTED
   - InteractionService - NOT IMPLEMENTED
   - MediaService - NOT IMPLEMENTED

### 🟡 Medium Priority

5. **Inconsistent Error Handling**
   - Proto defines Error message, but services use custom errors
   - No trace_id propagation for distributed tracing

6. **OTP Kafka Error Handling** (`vihi-user-service/internal/service/user.go:394`)
   - Comment says "don't fail" but code returns error
   - Creates orphaned OTP records if Kafka is down

7. **Rate Limit Calculation Bug** (`vihi-user-service/internal/service/user.go:366`)
   - Uses oldest OTP instead of newest for retry_after
   - Can show incorrect wait times


## Environment Variables Reference

### Gateway (.env)
```bash
PORT=8080
SERVICE_URL_USER=localhost:8081
SERVICE_URL_VIDEO=localhost:8082
SERVICE_URL_FEED=localhost:8084
SERVICE_URL_INTERACTION=localhost:8083
SERVICE_URL_MEDIA=localhost:8085
REDIS_ADDR=localhost:6379
REDIS_PASSWORD=
JWT_SECRET=your-secret-key-change-in-production
RATE_LIMIT_PER_MIN=60
RATE_LIMIT_PER_HOUR=1000
CIRCUIT_BREAKER_THRESHOLD=5
```

### User Service (.env)
```bash
PORT=8081
DATABASE_URL=postgres://user:pass@localhost:5432/vihi_db?sslmode=disable
REDIS_URL=localhost:6379
REDIS_PASSWORD=
JWT_SECRET=your-secret-key-change-in-production
ACCESS_TOKEN_EXPIRY=15m
REFRESH_TOKEN_EXPIRY=168h
GOOGLE_CLIENT_ID=your-google-client-id
GOOGLE_CLIENT_SECRET=your-google-client-secret
KAFKA_BROKERS=localhost:9092
KAFKA_EMAIL_TOPIC=email-notifications
KAFKA_SMS_TOPIC=sms-notifications
MAX_SESSIONS_PER_USER=5
OTP_EXPIRY=10m
DEFAULT_PAGE_SIZE=20
MAX_PAGE_SIZE=100
```


## Database Schema (User Service)

```sql
-- users table
CREATE TABLE users (
    id UUID PRIMARY KEY,
    username VARCHAR(50) UNIQUE NOT NULL,
    email VARCHAR(255) UNIQUE,
    phone VARCHAR(20) UNIQUE,
    password_hash VARCHAR(255),
    email_verified BOOLEAN DEFAULT FALSE,
    phone_verified BOOLEAN DEFAULT FALSE,
    google_id VARCHAR(255) UNIQUE,
    avatar_url TEXT,
    bio TEXT,
    auth_provider VARCHAR(20) NOT NULL, -- 'local', 'phone', 'google'
    username_change_count INTEGER DEFAULT 0,
    last_username_change TIMESTAMP,
    created_at TIMESTAMP NOT NULL,
    updated_at TIMESTAMP NOT NULL
);

-- sessions table
CREATE TABLE sessions (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token TEXT NOT NULL, -- ⚠️ ISSUE: Should not store access tokens
    refresh_token TEXT NOT NULL UNIQUE,
    device_id VARCHAR(255),
    device_name VARCHAR(255),
    ip_address VARCHAR(45),
    user_agent TEXT,
    expires_at TIMESTAMP NOT NULL,
    created_at TIMESTAMP NOT NULL,
    updated_at TIMESTAMP NOT NULL
);

-- follows table
CREATE TABLE follows (
    follower_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    following_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMP NOT NULL,
    PRIMARY KEY (follower_id, following_id)
);

-- otps table (email/phone verification)
CREATE TABLE otps (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    code VARCHAR(10) NOT NULL,
    type VARCHAR(50) NOT NULL, -- 'email_verification', 'phone_verification', etc.
    channel VARCHAR(20) NOT NULL, -- 'email', 'sms'
    verified_at TIMESTAMP,
    expires_at TIMESTAMP NOT NULL,
    created_at TIMESTAMP NOT NULL
);

-- phone_login_otps table (login/registration OTPs)
CREATE TABLE phone_login_otps (
    id UUID PRIMARY KEY,
    phone VARCHAR(20) NOT NULL,
    code VARCHAR(6) NOT NULL,
    attempts INTEGER DEFAULT 0,
    verified_at TIMESTAMP,
    expires_at TIMESTAMP NOT NULL,
    created_at TIMESTAMP NOT NULL
);
```


## Next Steps

### Immediate (Fix Critical Issues)
1. ✅ Refactor gateway to use generated Connect RPC clients
2. ✅ Add video_url field to Video proto
3. ✅ Remove access token from sessions table
4. ✅ Implement stateless JWT validation

### Short-term (Complete Core Features)
5. ⏳ Implement VideoService
6. ⏳ Implement FeedService
7. ⏳ Implement InteractionService
8. ⏳ Implement MediaService
9. ⏳ Standardize error handling with trace IDs

### Long-term (Production Readiness)
10. 📊 Add distributed tracing (OpenTelemetry)
11. 📊 Implement service mesh (Istio/Linkerd)
12. 🔒 Add API versioning
13. 🔒 Implement comprehensive monitoring
14. 🧪 Add integration tests
15. 📝 API documentation (Swagger/OpenAPI)
