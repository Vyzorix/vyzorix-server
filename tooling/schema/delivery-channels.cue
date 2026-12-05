package vyzorix

// DeliveryChannelStatus.
#DeliveryChannelStatus: {
        channel: string
        available: bool
        reason?: string
}

// DeliveryChannelsResult.
#DeliveryChannelsResult: {
        channels: [...#DeliveryChannelStatus]
}
