package nex

import (
	"fmt"
	"os"
	"strconv"

	nex "github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	commonRanking "github.com/PretendoNetwork/nex-protocols-common-go/v2/ranking"
	commonSecure "github.com/PretendoNetwork/nex-protocols-common-go/v2/secure-connection"
	ranking "github.com/PretendoNetwork/nex-protocols-go/v2/ranking"
	secure "github.com/PretendoNetwork/nex-protocols-go/v2/secure-connection"
	utility "github.com/PretendoNetwork/nex-protocols-go/v2/utility"

	"github.com/Protarium-Network/nano-assault-neo-nex/database"
	"github.com/Protarium-Network/nano-assault-neo-nex/globals"
)

func StartSecureServer() {
	globals.SecureServer = nex.NewPRUDPServer()

	// Wrong value = 106-0502 / endless CONNECT retransmit. Most 3.4.13 titles
	// on this stack need false; flip with PN_WO3_LEGACY_SIGNATURE=1.
	// LegacyConnectionSignature=True if the NEX version is lower than 3.2.0
	globals.SecureServer.PRUDPV1Settings.LegacyConnectionSignature = globals.LegacyConnectionSignature

	globals.SecureServer.LibraryVersions.SetDefault(nex.NewLibraryVersion(globals.NEXMajor, globals.NEXMinor, globals.NEXPatch))
	globals.SecureServer.AccessKey = globals.AccessKey

	globals.SecureEndpoint = nex.NewPRUDPEndPoint(1)
	globals.SecureEndpoint.IsSecureEndPoint = true
	globals.SecureEndpoint.ServerAccount = globals.SecureServerAccount
	globals.SecureEndpoint.AccountDetailsByPID = globals.AccountDetailsByPID
	globals.SecureEndpoint.AccountDetailsByUsername = globals.AccountDetailsByUsername

	globals.SecureServer.BindPRUDPEndPoint(globals.SecureEndpoint)

	// UseStructureHeader=True if the NEX version is lower than 3.3.0
	if globals.NEXMajor < 3 {
		globals.AuthenticationServer.ByteStreamSettings.UseStructureHeader = true
	} else if globals.NEXMajor == 3 && globals.NEXMinor < 3 {
		globals.AuthenticationServer.ByteStreamSettings.UseStructureHeader = true
	} else {
		globals.AuthenticationServer.ByteStreamSettings.UseStructureHeader = false
	}

	globals.SecureEndpoint.OnData(func(packet nex.PacketInterface) {
		request := packet.RMCMessage()
		if request == nil {
			return
		}

		fmt.Printf("[NAN Secure] PID=%d protocol=%s (0x%02X) method=0x%02X\n",
			uint64(packet.Sender().PID()),
			globals.GetProtocolNameByID(request.ProtocolID),
			request.ProtocolID,
			request.MethodID)
	})

	globals.SecureEndpoint.OnConnectionEnded(func(connection *nex.PRUDPConnection) {
		fmt.Printf("[NAN Secure] PID=%d disconnected\n", uint64(connection.PID()))
	})

	globals.SecureEndpoint.OnError(func(err *nex.Error) {
		globals.Logger.Errorf("[NAN Secure] %v", err)
	})

	secureProtocol := secure.NewProtocol()
	globals.SecureEndpoint.RegisterServiceProtocol(secureProtocol)

	commonSecureProtocol := commonSecure.NewCommonProtocol(secureProtocol)
	commonSecureProtocol.EnableInsecureRegister()
	commonSecureProtocol.CreateReportDBRecord = func(PID types.PID, ReportID types.UInt32, ReportData types.QBuffer) error {
		globals.Logger.Warningf("[NAN] Player report from PID %d (report ID %d, %d bytes) discarded: this server does not store reports",
			PID, ReportID, len(ReportData))
		return nil
	}

	// TODO - Change this?
	utilityProtocol := utility.NewProtocol()
	utilityProtocol.AcquireNexUniqueID = acquireNexUniqueID
	globals.SecureEndpoint.RegisterServiceProtocol(utilityProtocol)

	rankingProtocol := ranking.NewProtocol()
	rankingCommon := commonRanking.NewCommonProtocol(rankingProtocol)

	rankingCommon.GetRankingsAndCountByCategoryAndRankingOrderParam = database.GetRankingsAndCountByCategoryAndRankingOrderParam
	rankingCommon.UploadCommonData = database.UploadCommonData
	rankingCommon.InsertRankingByPIDAndRankingScoreData = database.InsertRankingByPIDAndRankingScoreData

	globals.SecureEndpoint.RegisterServiceProtocol(rankingProtocol)

	port, err := strconv.Atoi(os.Getenv("PN_NAN_SECURE_PORT"))
	if err != nil || port < 1 || port > 65535 {
		port = 60000
	}

	globals.Logger.Successf("[NAN] Secure server listening on UDP %d", port)
	globals.SecureServer.Listen(port)
}
